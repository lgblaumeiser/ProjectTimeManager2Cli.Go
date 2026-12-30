// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
)

type CredentialStore interface{}

type FileCredentialStore struct{ Path string }

func (s *FileCredentialStore) LoadCredentials() (Credentials, error) {
	return LoadCredentials(s.Path)
}
func (s *FileCredentialStore) SaveCredentials(c Credentials) error {
	return SaveCredentials(s.Path, c)
}
func (s *FileCredentialStore) DeleteCredentials() error {
	return DeleteCredentials(s.Path)
}

func ValidateState(got, want string) error {
	if got == "" || got != want {
		return fmt.Errorf("OIDC state mismatch")
	}
	return nil
}

func WaitForCallback(ctx context.Context, redirectURI, expectedState string, timeout time.Duration) (string, error) {
	parsed, err := url.Parse(redirectURI)
	if err != nil || parsed.Host == "" {
		return "", fmt.Errorf("invalid callback URI")
	}
	host, port, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		return "", fmt.Errorf("callback URI must include a fixed loopback port")
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return "", fmt.Errorf("callback URI must use localhost")
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, port))
	if err != nil {
		return "", fmt.Errorf("unable to start loopback callback")
	}
	defer listener.Close()

	callbackCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	result := make(chan struct {
		code string
		err  error
	}, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != parsed.Path {
			http.NotFound(w, r)
			return
		}
		if err := ValidateState(r.URL.Query().Get("state"), expectedState); err != nil {
			http.Error(w, "login failed: state mismatch", http.StatusBadRequest)
			select {
			case result <- struct {
				code string
				err  error
			}{"", err}:
			default:
			}
			return
		}
		if r.URL.Query().Get("error") != "" {
			err := fmt.Errorf("OIDC authorization rejected")
			http.Error(w, err.Error(), http.StatusBadRequest)
			select {
			case result <- struct {
				code string
				err  error
			}{"", err}:
			default:
			}
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			err := fmt.Errorf("OIDC callback missing authorization code")
			http.Error(w, err.Error(), http.StatusBadRequest)
			select {
			case result <- struct {
				code string
				err  error
			}{"", err}:
			default:
			}
			return
		}
		fmt.Fprintln(w, "Login successful. You may close this browser window.")
		select {
		case result <- struct {
			code string
			err  error
		}{code, nil}:
		default:
		}
	})}
	go server.Serve(listener)
	defer server.Close()

	select {
	case got := <-result:
		return got.code, got.err
	case <-callbackCtx.Done():
		return "", fmt.Errorf("OIDC login timed out")
	}
}

func randomState() (string, error) {
	verifier, _, err := NewPKCE()
	if err != nil {
		return "", err
	}
	return string(verifier), nil
}

func discovery(cfg config.Config) (authorizationEndpoint, tokenEndpoint, issuer, jwksURL string, err error) {
	issuer = strings.TrimRight(cfg.Issuer, "/")
	authorizationEndpoint = cfg.AuthorizationEndpoint
	tokenEndpoint = cfg.TokenEndpoint
	jwksURL = cfg.JWKSURL
	if authorizationEndpoint != "" && tokenEndpoint != "" && jwksURL != "" {
		return authorizationEndpoint, tokenEndpoint, issuer, jwksURL, nil
	}

	document, err := fetchDiscoveryDocument(issuer)
	if err != nil {
		return "", "", "", "", err
	}
	if authorizationEndpoint == "" {
		authorizationEndpoint = document.AuthorizationEndpoint
	}
	if tokenEndpoint == "" {
		tokenEndpoint = document.TokenEndpoint
	}
	if jwksURL == "" {
		jwksURL = document.JWKSURI
	}
	if authorizationEndpoint == "" || tokenEndpoint == "" {
		return "", "", "", "", fmt.Errorf("OIDC discovery missing endpoints")
	}
	return authorizationEndpoint, tokenEndpoint, issuer, jwksURL, nil
}

func refreshDiscovery(cfg config.Config) (tokenEndpoint, issuer string, err error) {
	issuer = strings.TrimRight(cfg.Issuer, "/")
	if cfg.TokenEndpoint != "" {
		return cfg.TokenEndpoint, issuer, nil
	}

	document, err := fetchDiscoveryDocument(issuer)
	if err != nil {
		return "", "", err
	}
	if document.TokenEndpoint == "" {
		return "", "", fmt.Errorf("OIDC discovery missing endpoints")
	}
	return document.TokenEndpoint, issuer, nil
}

func fetchDiscoveryDocument(issuer string) (struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}, error) {
	var document struct {
		Issuer                string `json:"issuer"`
		AuthorizationEndpoint string `json:"authorization_endpoint"`
		TokenEndpoint         string `json:"token_endpoint"`
		JWKSURI               string `json:"jwks_uri"`
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, issuer+"/.well-known/openid-configuration", nil)
	if err != nil {
		return document, fmt.Errorf("unable to build OIDC discovery request")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return document, fmt.Errorf("OIDC discovery failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return document, fmt.Errorf("OIDC discovery returned status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&document); err != nil {
		return document, fmt.Errorf("invalid OIDC discovery document")
	}
	if document.Issuer == "" || strings.TrimRight(document.Issuer, "/") != issuer {
		return document, fmt.Errorf("OIDC discovery issuer mismatch")
	}
	return document, nil
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	IDToken          string `json:"id_token"`
	TokenType        string `json:"token_type"`
	ExpiresIn        int64  `json:"expires_in"`
	RefreshExpiresIn int64  `json:"refresh_expires_in"`
	Scope            string `json:"scope"`
}

func exchange(ctx context.Context, endpoint string, values url.Values) (tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return tokenResponse{}, fmt.Errorf("unable to build token request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return tokenResponse{}, fmt.Errorf("token exchange failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		io.Copy(io.Discard, resp.Body)
		return tokenResponse{}, fmt.Errorf("token exchange returned status %d", resp.StatusCode)
	}
	var tokens tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokens); err != nil {
		return tokenResponse{}, fmt.Errorf("invalid token response")
	}
	if tokens.AccessToken == "" {
		return tokenResponse{}, fmt.Errorf("token response missing access token")
	}
	return tokens, nil
}

func validateTokenResponseScopes(requested []string, returnedScope string) error {
	if strings.TrimSpace(returnedScope) == "" {
		return nil
	}
	returned := make(map[string]bool)
	for _, scope := range strings.Fields(returnedScope) {
		returned[scope] = true
	}

	required := []string{"openid", "ptm:access"}
	for _, scope := range requested {
		if scope != "" && scope != "offline_access" {
			required = append(required, scope)
		}
	}
	checked := make(map[string]bool)
	for _, scope := range required {
		if checked[scope] {
			continue
		}
		checked[scope] = true
		if !returned[scope] {
			return fmt.Errorf("token response missing required scope %q", scope)
		}
	}
	return nil
}

func validateIDToken(raw, issuer, audience string) error {
	if raw == "" {
		return fmt.Errorf("ID token is required")
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return fmt.Errorf("invalid ID token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("invalid ID token")
	}
	var claims struct {
		Issuer   string `json:"iss"`
		Audience any    `json:"aud"`
		Exp      int64  `json:"exp"`
		Nbf      int64  `json:"nbf"`
		Iat      int64  `json:"iat"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return fmt.Errorf("invalid ID token")
	}
	if claims.Exp <= 0 {
		return fmt.Errorf("ID token missing exp claim")
	}
	if issuer != "" && (claims.Issuer == "" || (claims.Issuer != issuer && strings.TrimRight(claims.Issuer, "/") != strings.TrimRight(issuer, "/"))) {
		return fmt.Errorf("ID token issuer mismatch")
	}
	if audience != "" {
		valid := false
		switch aud := claims.Audience.(type) {
		case string:
			valid = aud == audience
		case []any:
			for _, item := range aud {
				if item == audience {
					valid = true
				}
			}
		}
		if !valid {
			return fmt.Errorf("ID token audience mismatch")
		}
	}
	now := time.Now().Unix()
	if now >= claims.Exp {
		return fmt.Errorf("ID token expired")
	}
	if claims.Nbf != 0 && now < claims.Nbf {
		return fmt.Errorf("ID token not active")
	}
	if claims.Iat != 0 {
		if now < claims.Iat {
			return fmt.Errorf("ID token iat is in the future")
		}
		if claims.Iat >= claims.Exp {
			return fmt.Errorf("ID token iat is not before exp")
		}
	}
	return nil
}

func validateIDTokenWithJWKS(ctx context.Context, raw, issuer, audience string, cfg config.Config) error {
	if raw == "" {
		return fmt.Errorf("ID token is required")
	}
	if cfg.JWKSURL == "" {
		return fmt.Errorf("JWKS URL is required")
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return fmt.Errorf("invalid ID token")
	}
	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return fmt.Errorf("invalid ID token")
	}
	var header struct {
		Algorithm string `json:"alg"`
		KeyID     string `json:"kid"`
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil || header.Algorithm != "RS256" {
		return fmt.Errorf("unsupported ID token algorithm")
	}
	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return fmt.Errorf("invalid ID token")
	}
	var claims struct {
		Issuer string `json:"iss"`
		Aud    any    `json:"aud"`
		Exp    int64  `json:"exp"`
		Nbf    int64  `json:"nbf"`
		Iat    int64  `json:"iat"`
	}
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return fmt.Errorf("invalid ID token")
	}
	if claims.Exp <= 0 {
		return fmt.Errorf("ID token missing exp claim")
	}
	if issuer != "" && (claims.Issuer == "" || (claims.Issuer != issuer && strings.TrimRight(claims.Issuer, "/") != strings.TrimRight(issuer, "/"))) {
		return fmt.Errorf("ID token issuer mismatch")
	}
	if audience != "" {
		valid := false
		switch aud := claims.Aud.(type) {
		case string:
			valid = aud == audience
		case []any:
			for _, item := range aud {
				if item == audience {
					valid = true
				}
			}
		}
		if !valid {
			return fmt.Errorf("ID token audience mismatch")
		}
	}
	now := time.Now().Unix()
	if claims.Exp != 0 && now >= claims.Exp {
		return fmt.Errorf("ID token expired")
	}
	if claims.Nbf != 0 && now < claims.Nbf {
		return fmt.Errorf("ID token not active")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.JWKSURL, nil)
	if err != nil {
		return fmt.Errorf("unable to build JWKS request")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("JWKS request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("JWKS request returned status %d", resp.StatusCode)
	}
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return fmt.Errorf("invalid JWKS document")
	}
	var public *rsa.PublicKey
	for _, key := range jwks.Keys {
		if header.KeyID != "" && key.Kty == "RSA" && key.Kid == header.KeyID && (key.Use == "" || key.Use == "sig") && (key.Alg == "" || key.Alg == "RS256") {
			nBytes, err := base64.RawURLEncoding.DecodeString(key.N)
			if err != nil {
				continue
			}
			eBytes, err := base64.RawURLEncoding.DecodeString(key.E)
			if err != nil {
				continue
			}
			e := 0
			for _, b := range eBytes {
				e = e*256 + int(b)
			}
			public = &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}
			break
		}
	}
	if public == nil {
		return fmt.Errorf("ID token signing key not found")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return fmt.Errorf("invalid ID token signature")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(public, crypto.SHA256, digest[:], signature); err != nil {
		return fmt.Errorf("invalid ID token signature")
	}
	return nil
}

func saveCredentialStore(store CredentialStore, credentials Credentials) error {
	if store == nil {
		return fmt.Errorf("credential store unavailable")
	}
	switch s := store.(type) {
	case interface{ SaveCredentials(Credentials) error }:
		return s.SaveCredentials(credentials)
	case interface{ Save(Credentials) error }:
		return s.Save(credentials)
	default:
		return fmt.Errorf("credential store cannot save credentials")
	}
}

func Login(ctx context.Context, cfg config.Config, store CredentialStore) (Credentials, error) {
	authorizationEndpoint, tokenEndpoint, issuer, jwksURL, err := discovery(cfg)
	if err != nil {
		return Credentials{}, err
	}
	if jwksURL == "" {
		return Credentials{}, fmt.Errorf("OIDC discovery missing jwks_uri")
	}
	cfg.JWKSURL = jwksURL

	detectedRedirect := cfg.RedirectURI
	if detectedRedirect == "" {
		port := cfg.CallbackPort
		if port == 0 {
			port = 37623
		}
		detectedRedirect = fmt.Sprintf("http://127.0.0.1:%d/callback", port)
	}
	redirectURI := detectedRedirect
	parsedRedirect, err := url.Parse(redirectURI)
	if err != nil || parsedRedirect.Scheme != "http" {
		return Credentials{}, fmt.Errorf("invalid callback URI")
	}
	host := strings.ToLower(parsedRedirect.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return Credentials{}, fmt.Errorf("callback URI must use localhost")
	}
	callbackPort, err := strconv.Atoi(parsedRedirect.Port())
	if err != nil || parsedRedirect.Port() == "" {
		return Credentials{}, fmt.Errorf("callback URI must include a fixed loopback port")
	}
	if cfg.CallbackPort != 0 && callbackPort != cfg.CallbackPort {
		return Credentials{}, fmt.Errorf("callback URI port does not match callback port")
	}
	verifier, challenge, err := NewPKCE()
	if err != nil {
		return Credentials{}, err
	}
	state, err := randomState()
	if err != nil {
		return Credentials{}, err
	}

	callbackCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	callbackResult := make(chan struct {
		code string
		err  error
	}, 1)
	go func() {
		code, err := WaitForCallback(callbackCtx, redirectURI, state, 2*time.Minute)
		callbackResult <- struct {
			code string
			err  error
		}{code, err}
	}()

	params := url.Values{}
	params.Set("response_type", "code")
	params.Set("client_id", cfg.ClientID)
	params.Set("redirect_uri", redirectURI)
	params.Set("scope", strings.Join(cfg.Scopes, " "))
	params.Set("state", state)
	params.Set("code_challenge", string(challenge))
	params.Set("code_challenge_method", "S256")
	authorizationURL, err := url.Parse(authorizationEndpoint)
	if err != nil {
		return Credentials{}, fmt.Errorf("invalid authorization endpoint")
	}
	authorizationURL.RawQuery = params.Encode()
	if err := BrowserOpener(authorizationURL.String()); err != nil {
		cancel()
		return Credentials{}, err
	}

	got := <-callbackResult
	if got.err != nil {
		return Credentials{}, got.err
	}
	values := url.Values{}
	values.Set("grant_type", "authorization_code")
	values.Set("code", got.code)
	values.Set("redirect_uri", redirectURI)
	values.Set("client_id", cfg.ClientID)
	values.Set("code_verifier", string(verifier))
	tokens, err := exchange(ctx, tokenEndpoint, values)
	if err != nil {
		return Credentials{}, err
	}
	if err := validateTokenResponseScopes(cfg.Scopes, tokens.Scope); err != nil {
		return Credentials{}, err
	}
	if err := validateIDTokenWithJWKS(ctx, tokens.IDToken, issuer, cfg.Audience, cfg); err != nil {
		return Credentials{}, err
	}
	if err := validateTokenResponseScopes(cfg.Scopes, tokens.Scope); err != nil {
		return Credentials{}, err
	}

	now := time.Now()
	credentials := Credentials{
		Issuer: issuer, ClientID: cfg.ClientID,
		AccessToken: tokens.AccessToken, RefreshToken: tokens.RefreshToken,
		Scopes: append([]string(nil), cfg.Scopes...),
	}
	if tokens.ExpiresIn > 0 {
		credentials.AccessExpiry = now.Add(time.Duration(tokens.ExpiresIn) * time.Second)
		credentials.AccessExpiresAt = credentials.AccessExpiry
	}
	if tokens.RefreshExpiresIn > 0 {
		credentials.RefreshExpiry = now.Add(time.Duration(tokens.RefreshExpiresIn) * time.Second)
		credentials.RefreshExpiresAt = credentials.RefreshExpiry
	}
	if tokens.Scope != "" {
		credentials.Scopes = strings.Fields(tokens.Scope)
	}
	if err := saveCredentialStore(store, credentials); err != nil {
		return Credentials{}, err
	}
	return credentials, nil
}

func NeedsRefresh(credentials Credentials, now time.Time, threshold time.Duration) bool {
	if credentials.AccessToken == "" {
		return true
	}
	if credentials.AccessExpiry.IsZero() {
		return false
	}
	return !now.Before(credentials.AccessExpiry.Add(-threshold))
}

func Refresh(ctx context.Context, cfg config.Config, credentials Credentials) (Credentials, error) {
	if !credentials.RefreshExpiry.IsZero() && !time.Now().Before(credentials.RefreshExpiry) {
		return Credentials{}, fmt.Errorf("login required: refresh token expired")
	}
	if credentials.RefreshToken == "" {
		return Credentials{}, fmt.Errorf("login required: no refresh token configured")
	}
	tokenEndpoint, issuer, err := refreshDiscovery(cfg)
	if err != nil {
		return Credentials{}, err
	}
	values := url.Values{}
	values.Set("grant_type", "refresh_token")
	values.Set("refresh_token", credentials.RefreshToken)
	values.Set("client_id", credentials.ClientID)
	if credentials.ClientID == "" {
		values.Set("client_id", cfg.ClientID)
	}
	tokens, err := exchange(ctx, tokenEndpoint, values)
	if err != nil {
		return Credentials{}, fmt.Errorf("login required: refresh failed")
	}

	now := time.Now()
	updated := credentials
	updated.Issuer = issuer
	updated.AccessToken = tokens.AccessToken
	if tokens.RefreshToken != "" {
		updated.RefreshToken = tokens.RefreshToken
	}
	if tokens.ExpiresIn > 0 {
		updated.AccessExpiry = now.Add(time.Duration(tokens.ExpiresIn) * time.Second)
		updated.AccessExpiresAt = updated.AccessExpiry
	}
	if tokens.RefreshExpiresIn > 0 {
		updated.RefreshExpiry = now.Add(time.Duration(tokens.RefreshExpiresIn) * time.Second)
		updated.RefreshExpiresAt = updated.RefreshExpiry
	}
	if tokens.Scope != "" {
		updated.Scopes = strings.Fields(tokens.Scope)
		required := cfg.Scopes
		if len(required) == 0 {
			required = credentials.Scopes
		}
		if err := validateTokenResponseScopes(required, tokens.Scope); err != nil {
			return Credentials{}, fmt.Errorf("login required: %w", err)
		}
	}
	return updated, nil
}

func RefreshAndSave(ctx context.Context, cfg config.Config, credentials Credentials, store CredentialStore) (Credentials, error) {
	updated, err := Refresh(ctx, cfg, credentials)
	if err != nil {
		return Credentials{}, err
	}
	if err := saveCredentialStore(store, updated); err != nil {
		return Credentials{}, err
	}
	return updated, nil
}
