// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type testTokenProvider struct{}

func (testTokenProvider) AccessToken(context.Context) (string, error) {
	return "secret-access-token", nil
}

func TestListActivitiesAndBearerHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/activities" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
		if r.URL.Query().Get("hidden") != "true" {
			t.Fatal("hidden query missing")
		}
		if r.Header.Get("Authorization") != "Bearer secret-access-token" {
			t.Fatal("bearer authorization missing")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}]`)
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client(), testTokenProvider{})
	got, err := client.ListActivities(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != 7 {
		t.Fatalf("activities = %#v", got)
	}
}

func TestHTTPErrorStatusMessageAndOperation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, "invalid booking")
	}))
	defer server.Close()

	_, err := NewClient(server.URL, server.Client(), testTokenProvider{}).ListBookings(context.Background(), "2026-12-30", "")
	var httpErr *HTTPError
	if !AsHTTPError(err, &httpErr) {
		t.Fatalf("error = %T %v", err, err)
	}
	if httpErr.StatusCode != 400 || httpErr.Message != "invalid booking" || httpErr.Operation != "getBookings" {
		t.Fatalf("HTTPError = %#v", httpErr)
	}
}

func TestHTTPStatusMappings(t *testing.T) {
	statuses := []int{400, 401, 403, 404, 500}
	for _, status := range statuses {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				_, _ = io.WriteString(w, "safe response")
			}))
			defer server.Close()
			_, err := NewClient(server.URL, server.Client(), testTokenProvider{}).ListActivities(context.Background())
			var httpErr *HTTPError
			if !AsHTTPError(err, &httpErr) || httpErr.StatusCode != status {
				t.Fatalf("error = %#v", err)
			}
			if httpErr.Operation != "getActivities" {
				t.Fatalf("operation = %q", httpErr.Operation)
			}
		})
	}
}

func TestDeletePreserves204AsNoContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	deleted, err := NewClient(server.URL, server.Client(), testTokenProvider{}).DeleteActivity(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("204 was not preserved as deleted result")
	}
}

func TestAnalysis204IsDistinctFromContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	got, err := NewClient(server.URL, server.Client(), testTokenProvider{}).RunAnalysis(context.Background(), "hours", "2026-12-01")
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("204 analysis = %#v, want nil", got)
	}
}

func TestRestoreRejectsArchiveOverLimitBeforeRequest(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	err := NewClient(server.URL, server.Client(), testTokenProvider{}).Restore(context.Background(), strings.NewReader(strings.Repeat("x", int(MaxRestoreBytes)+1)))
	if err == nil {
		t.Fatal("oversized restore accepted")
	}
	if called {
		t.Fatal("oversized restore reached server")
	}
}

func TestBackupAndRestoreBinary(t *testing.T) {
	archive := []byte("PK\x03\x04backup")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(archive)
		case http.MethodPut:
			body, err := io.ReadAll(io.LimitReader(r.Body, MaxRestoreBytes+1))
			if err != nil || string(body) != string(archive) {
				t.Fatalf("restore body = %q, %v", body, err)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected method %s", r.Method)
		}
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client(), testTokenProvider{})
	got, err := client.Backup(context.Background())
	if err != nil || string(got) != string(archive) {
		t.Fatalf("backup = %q, %v", got, err)
	}
	if err := client.Restore(context.Background(), strings.NewReader(string(archive))); err != nil {
		t.Fatal(err)
	}
}
