// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
)

type memoryCredentialStore struct {
	credentials Credentials
}

func (s *memoryCredentialStore) LoadCredentials() (Credentials, error) { return s.credentials, nil }
func (s *memoryCredentialStore) SaveCredentials(c Credentials) error   { s.credentials = c; return nil }
func (s *memoryCredentialStore) DeleteCredentials() error              { s.credentials = Credentials{}; return nil }

func TestValidateStateMismatch(t *testing.T) {
	if err := ValidateState("different", "expected"); err == nil {
		t.Fatal("state mismatch accepted")
	}
}

func TestWaitForCallbackSuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	redirectURI := "http://127.0.0.1:37624/callback"
	result := make(chan struct {
		code string
		err  error
	}, 1)
	go func() {
		code, err := WaitForCallback(ctx, redirectURI, "expected", time.Second)
		result <- struct {
			code string
			err  error
		}{code, err}
	}()
	time.Sleep(20 * time.Millisecond)
	resp, err := http.Get(redirectURI + "?code=good-code&state=expected")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	got := <-result
	if got.err != nil {
		t.Fatal(got.err)
	}
	if got.code != "good-code" {
		t.Fatalf("callback code = %q, want good-code", got.code)
	}
}

func TestWaitForCallbackTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := WaitForCallback(ctx, "http://127.0.0.1:0/callback", "expected", 20*time.Millisecond)
	if err == nil {
		t.Fatal("callback timeout returned no error")
	}
}

func TestRefreshRotatesRefreshToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.FormValue("grant_type") != "refresh_token" {
			t.Fatalf("unexpected refresh request: %s %v", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","refresh_token":"new-refresh","expires_in":900,"refresh_expires_in":3600,"scope":"openid ptm:access"}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.TokenEndpoint = server.URL
	creds := Credentials{Issuer: server.URL, ClientID: cfg.ClientID, AccessToken: "old-access", RefreshToken: "old-refresh", AccessExpiry: time.Now().Add(time.Minute)}
	got, err := Refresh(context.Background(), cfg, creds)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "new-access" || got.RefreshToken != "new-refresh" {
		t.Fatal("refresh did not rotate tokens")
	}
}

func TestRefreshExplicitTokenEndpointWithoutAuthorizationEndpoint(t *testing.T) {
	getRequests := 0
	issuerServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		getRequests++
		http.Error(w, "discovery should not be requested", http.StatusInternalServerError)
	}))
	defer issuerServer.Close()

	tokenServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.FormValue("grant_type") != "refresh_token" {
			t.Fatalf("unexpected refresh request: %s %v", r.Method, r.URL.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","refresh_token":"new-refresh","expires_in":900}`))
	}))
	defer tokenServer.Close()

	cfg := config.Default()
	cfg.Issuer = issuerServer.URL
	cfg.AuthorizationEndpoint = ""
	cfg.TokenEndpoint = tokenServer.URL
	creds := Credentials{Issuer: issuerServer.URL, ClientID: cfg.ClientID, RefreshToken: "old-refresh", AccessToken: "old-access"}

	got, err := Refresh(context.Background(), cfg, creds)
	if err != nil {
		t.Fatalf("Refresh() failed: %v", err)
	}
	if got.AccessToken != "new-access" {
		t.Fatalf("access token = %q, want new-access", got.AccessToken)
	}
	if getRequests != 0 {
		t.Fatalf("discovery GET count = %d, want 0", getRequests)
	}
}

func TestDiscoveryRejectsIssuerMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issuer":"https://other.example","authorization_endpoint":"https://other.example/authorize","token_endpoint":"https://other.example/token"}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.AuthorizationEndpoint = ""
	cfg.TokenEndpoint = ""
	_, _, _, _, err := discovery(cfg)
	if err == nil || !strings.Contains(err.Error(), "issuer mismatch") {
		t.Fatalf("discovery issuer mismatch error = %v", err)
	}
}

func TestLoginCallbackStateMismatch(t *testing.T) {
	listenerURL, _ := url.Parse("http://127.0.0.1:37623/callback")
	_ = listenerURL
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"access","refresh_token":"refresh","expires_in":900}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.AuthorizationEndpoint = server.URL + "/authorize"
	cfg.TokenEndpoint = server.URL + "/token"
	cfg.RedirectURI = "http://127.0.0.1:37623/callback"
	cfg.JWKSURL = "https://issuer.example/jwks"

	store := &memoryCredentialStore{}
	old := BrowserOpener
	BrowserOpener = func(rawURL string) error {
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return err
		}
		gotState := parsed.Query().Get("state")
		go func() {
			resp, err := http.Get("http://127.0.0.1:37623/callback?state=wrong&code=unused")
			if err == nil {
				resp.Body.Close()
			}
		}()
		_ = gotState
		return nil
	}
	defer func() { BrowserOpener = old }()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, err := Login(ctx, cfg, store)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "state") {
		t.Fatalf("Login mismatch error = %v", err)
	}
}

func TestRefreshExpiryRequiresLoginImmediately(t *testing.T) {
	cfg := config.Default()
	creds := Credentials{RefreshToken: "refresh", RefreshExpiry: time.Now().Add(-time.Minute)}
	_, err := Refresh(context.Background(), cfg, creds)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "login required") {
		t.Fatalf("expired refresh error = %v, want login required", err)
	}
}

func TestRefreshAndSavePersistsUpdatedCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"rotated-access","refresh_token":"rotated-refresh","expires_in":900,"scope":"openid ptm:access"}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.TokenEndpoint = server.URL
	store := &memoryCredentialStore{}
	initial := Credentials{Issuer: server.URL, ClientID: cfg.ClientID, AccessToken: "old-access", RefreshToken: "old-refresh", Scopes: []string{"openid", "ptm:access"}}

	got, err := RefreshAndSave(context.Background(), cfg, initial, store)
	if err != nil {
		t.Fatal(err)
	}
	if store.credentials.AccessToken != got.AccessToken || got.RefreshToken != "rotated-refresh" {
		t.Fatal("RefreshAndSave did not persist rotated credentials")
	}
}

func TestRefreshRejectsMissingRequiredScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","expires_in":900,"scope":"openid"}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.TokenEndpoint = server.URL
	cfg.Scopes = []string{"openid", "ptm:access"}
	creds := Credentials{Issuer: server.URL, ClientID: cfg.ClientID, RefreshToken: "old-refresh", Scopes: []string{"openid", "ptm:access"}}
	_, err := Refresh(context.Background(), cfg, creds)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "scope") {
		t.Fatalf("missing scope error = %v", err)
	}
}

func TestRefreshPreservesScopesWhenResponseOmitsScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","expires_in":900}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.TokenEndpoint = server.URL
	cfg.Scopes = nil
	creds := Credentials{Issuer: server.URL, ClientID: cfg.ClientID, RefreshToken: "old-refresh", Scopes: []string{"openid", "ptm:access"}}
	got, err := Refresh(context.Background(), cfg, creds)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Scopes) != 2 || got.Scopes[1] != "ptm:access" {
		t.Fatalf("preserved scopes = %v", got.Scopes)
	}
}

func TestRefreshAcceptsMissingOfflineAccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","expires_in":900,"scope":"openid ptm:access"}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.TokenEndpoint = server.URL
	cfg.Scopes = []string{"openid", "offline_access", "ptm:access"}
	creds := Credentials{Issuer: server.URL, ClientID: cfg.ClientID, RefreshToken: "old-refresh", Scopes: []string{"openid", "offline_access", "ptm:access"}}

	got, err := Refresh(context.Background(), cfg, creds)
	if err != nil {
		t.Fatalf("refresh rejected response without offline_access: %v", err)
	}
	if len(got.Scopes) != 2 || got.Scopes[0] != "openid" || got.Scopes[1] != "ptm:access" {
		t.Fatalf("refreshed scopes = %v, want openid and ptm:access", got.Scopes)
	}
}

func TestRefreshRejectsMissingConfiguredAccessScope(t *testing.T) {
	for _, test := range []struct {
		name  string
		scope string
	}{
		{name: "missing openid", scope: "ptm:access"},
		{name: "missing ptm access", scope: "openid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"access_token":"new-access","expires_in":900,"scope":"` + test.scope + `"}`))
			}))
			defer server.Close()

			cfg := config.Default()
			cfg.Issuer = server.URL
			cfg.TokenEndpoint = server.URL
			cfg.Scopes = []string{"openid", "offline_access", "ptm:access"}
			creds := Credentials{Issuer: server.URL, ClientID: cfg.ClientID, RefreshToken: "old-refresh", Scopes: cfg.Scopes}

			_, err := Refresh(context.Background(), cfg, creds)
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), "scope") {
				t.Fatalf("missing scope error = %v, want required scope rejection", err)
			}
		})
	}
}

func TestDiscoveryResolvesJWKSURI(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"issuer":"` + server.URL + `","authorization_endpoint":"` + server.URL + `/authorize","token_endpoint":"` + server.URL + `/token","jwks_uri":"` + server.URL + `/jwks"}`))
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Issuer = server.URL
	cfg.AuthorizationEndpoint = ""
	cfg.TokenEndpoint = ""

	_, _, _, jwksURL, err := discovery(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if jwksURL != server.URL+"/jwks" {
		t.Fatalf("JWKS URL = %q, want %q", jwksURL, server.URL+"/jwks")
	}
}

const serverURLPlaceholder = "SERVER_URL"

func TestValidateIDTokenWithJWKSRejectsMissingToken(t *testing.T) {
	cfg := config.Default()
	cfg.JWKSURL = "https://issuer.example/jwks"
	if err := validateIDTokenWithJWKS(context.Background(), "", cfg.Issuer, cfg.Audience, cfg); err == nil {
		t.Fatal("missing ID token was accepted")
	}
}

func TestValidateIDTokenWithJWKSVerifiesRS256(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	n := base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes())
	eBytes := big.NewInt(int64(key.PublicKey.E)).Bytes()
	e := base64.RawURLEncoding.EncodeToString(eBytes)

	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{"kty": "RSA", "kid": "test-key", "use": "sig", "alg": "RS256", "n": n, "e": e}}})
	}))
	defer jwks.Close()

	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"test-key","typ":"JWT"}`))
	payloadBytes, _ := json.Marshal(map[string]any{
		"iss": "https://issuer.example",
		"aud": "ptm-cli",
		"exp": time.Now().Add(time.Hour).Unix(),
		"iat": time.Now().Add(-time.Minute).Unix(),
		"nbf": time.Now().Add(-time.Minute).Unix(),
	})
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signed := header + "." + payload
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	raw := signed + "." + base64.RawURLEncoding.EncodeToString(signature)

	cfg := config.Default()
	cfg.Issuer = "https://issuer.example"
	cfg.Audience = "ptm-cli"
	cfg.JWKSURL = jwks.URL
	if err := validateIDTokenWithJWKS(context.Background(), raw, cfg.Issuer, cfg.Audience, cfg); err != nil {
		t.Fatalf("valid signed ID token rejected: %v", err)
	}
}

func TestValidateIDTokenWithJWKSRejectsUnsuitableKeys(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	n := base64.RawURLEncoding.EncodeToString(key.PublicKey.N.Bytes())
	e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.PublicKey.E)).Bytes())

	for _, test := range []struct {
		name string
		jwk  map[string]any
	}{
		{name: "wrong use", jwk: map[string]any{"kty": "RSA", "kid": "test-key", "use": "enc", "alg": "RS256", "n": n, "e": e}},
		{name: "wrong alg", jwk: map[string]any{"kty": "RSA", "kid": "test-key", "use": "sig", "alg": "RS512", "n": n, "e": e}},
		{name: "wrong kid", jwk: map[string]any{"kty": "RSA", "kid": "other-key", "use": "sig", "alg": "RS256", "n": n, "e": e}},
		{name: "not RSA", jwk: map[string]any{"kty": "EC", "kid": "test-key", "use": "sig", "alg": "RS256", "n": n, "e": e}},
	} {
		t.Run(test.name, func(t *testing.T) {
			jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{test.jwk}})
			}))
			defer jwks.Close()

			header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"test-key","typ":"JWT"}`))
			payloadBytes, _ := json.Marshal(map[string]any{
				"iss": "https://issuer.example",
				"aud": "ptm-cli",
				"exp": time.Now().Add(time.Hour).Unix(),
				"iat": time.Now().Add(-time.Minute).Unix(),
				"nbf": time.Now().Add(-time.Minute).Unix(),
			})
			payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
			signed := header + "." + payload
			digest := sha256.Sum256([]byte(signed))
			signature, signErr := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
			if signErr != nil {
				t.Fatal(signErr)
			}
			raw := signed + "." + base64.RawURLEncoding.EncodeToString(signature)
			cfg := config.Default()
			cfg.Issuer = "https://issuer.example"
			cfg.Audience = "ptm-cli"
			cfg.JWKSURL = jwks.URL
			if err := validateIDTokenWithJWKS(context.Background(), raw, cfg.Issuer, cfg.Audience, cfg); err == nil {
				t.Fatal("unsuitable JWKS key was accepted")
			}
		})
	}
}

func TestValidateTokenResponseScopes(t *testing.T) {
	for _, test := range []struct {
		name      string
		requested []string
		returned  string
		wantErr   bool
	}{
		{name: "response scope omitted", requested: []string{"openid", "offline_access", "ptm:access"}, returned: "", wantErr: false},
		{name: "all required scopes", requested: []string{"openid", "offline_access", "ptm:access"}, returned: "openid ptm:access", wantErr: false},
		{name: "missing openid", requested: []string{"openid", "ptm:access"}, returned: "ptm:access", wantErr: true},
		{name: "missing ptm access", requested: []string{"openid", "ptm:access"}, returned: "openid", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateTokenResponseScopes(test.requested, test.returned)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateTokenResponseScopes() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestValidateIDTokenRequiresExpAndValidatesIAT(t *testing.T) {
	encodePayload := func(claims map[string]any) string {
		payload, _ := json.Marshal(claims)
		return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
	}

	for _, test := range []struct {
		name    string
		claims  map[string]any
		wantErr string
	}{
		{name: "missing exp", claims: map[string]any{"iss": "https://issuer.example", "aud": "ptm-cli", "iat": time.Now().Unix()}, wantErr: "exp"},
		{name: "zero exp", claims: map[string]any{"iss": "https://issuer.example", "aud": "ptm-cli", "exp": int64(0), "iat": time.Now().Add(-time.Minute).Unix()}, wantErr: "exp"},
		{name: "expired", claims: map[string]any{"iss": "https://issuer.example", "aud": "ptm-cli", "exp": time.Now().Add(-time.Minute).Unix(), "iat": time.Now().Add(-time.Hour).Unix()}, wantErr: "expired"},
		{name: "not active", claims: map[string]any{"iss": "https://issuer.example", "aud": "ptm-cli", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Add(-time.Minute).Unix(), "nbf": time.Now().Add(time.Minute).Unix()}, wantErr: "not active"},
		{name: "future iat", claims: map[string]any{"iss": "https://issuer.example", "aud": "ptm-cli", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Add(time.Minute).Unix()}, wantErr: "iat"},
		{name: "valid", claims: map[string]any{"iss": "https://issuer.example", "aud": "ptm-cli", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Add(-time.Minute).Unix(), "nbf": time.Now().Add(-time.Minute).Unix()}, wantErr: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateIDToken(encodePayload(test.claims), "https://issuer.example", "ptm-cli")
			if test.wantErr == "" {
				if err != nil {
					t.Fatalf("validateIDToken() error = %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), test.wantErr) {
				t.Fatalf("validateIDToken() error = %v, want containing %q", err, test.wantErr)
			}
		})
	}
}

func TestValidateIDTokenRejectsIssuerAndAudienceMismatch(t *testing.T) {
	makeRaw := func(claims map[string]any) string {
		payload, _ := json.Marshal(claims)
		return "header." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
	}
	base := map[string]any{"exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Add(-time.Minute).Unix()}

	issuerClaims := copyClaims(base)
	issuerClaims["iss"] = "https://other.example"
	issuerClaims["aud"] = "ptm-cli"
	if err := validateIDToken(makeRaw(issuerClaims), "https://issuer.example", "ptm-cli"); err == nil || !strings.Contains(err.Error(), "issuer") {
		t.Fatalf("issuer mismatch error = %v", err)
	}

	audienceClaims := copyClaims(base)
	audienceClaims["iss"] = "https://issuer.example"
	audienceClaims["aud"] = "other-client"
	if err := validateIDToken(makeRaw(audienceClaims), "https://issuer.example", "ptm-cli"); err == nil || !strings.Contains(err.Error(), "audience") {
		t.Fatalf("audience mismatch error = %v", err)
	}
}

func copyClaims(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}
