// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"context"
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
	_, _, _, err := discovery(cfg)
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
