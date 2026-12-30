// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/auth"
)

func saveTask6Credentials(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	if err := auth.SaveCredentials(path, auth.Credentials{AccessToken: "task6-token", AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
}

func TestActivityAliasesAndFields(t *testing.T) {
	saveTask6Credentials(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/activities" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}`))
			return
		}
		if r.URL.Path == "/activities" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}]`))
			return
		}
		if r.URL.Path == "/activities/7" && r.Method == http.MethodPatch {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":7,"projectName":"PTM","activityName":"Review","projectId":"P","activityId":"A","hidden":false}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	for _, command := range []string{"aa", "add_activity"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "--project-name", "PTM", "--activity-name", "Coding", "--project-id", "P", "--activity-id", "A"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s: code=%d stderr=%q", command, code, stderr.String())
		}
	}
	for _, command := range []string{"la", "list_activities"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s: code=%d stderr=%q", command, code, stderr.String())
		}
		if !bytes.Contains(stdout.Bytes(), []byte(`"id"`)) {
			t.Fatalf("%s JSON=%q", command, stdout.String())
		}
	}

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"ca", "7", "--activity-name", "Review", "--format=json"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("change: code=%d stderr=%q", code, stderr.String())
	}
}

func TestActivityDelete204(t *testing.T) {
	saveTask6Credentials(t)
	deleteCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		deleteCalls++
		if r.Method != http.MethodDelete || r.URL.Path != "/activities/7" {
			t.Errorf("delete request = %s %s, want DELETE /activities/7", r.Method, r.URL.RequestURI())
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	for _, tt := range []struct {
		name     string
		args     []string
		wantJSON bool
	}{
		{name: "abbreviation JSON", args: []string{"da", "7", "--format=json"}, wantJSON: true},
		{name: "long name table", args: []string{"delete_activity", "7"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := NewApp("test").Run(tt.args, &stdout, &stderr)
			if code != ExitSuccess {
				t.Fatalf("delete: code=%d stderr=%q", code, stderr.String())
			}
			if tt.wantJSON {
				if stdout.String() != "{\"success\":true}\n" {
					t.Fatalf("delete JSON = %q, want success JSON", stdout.String())
				}
			} else if stdout.String() != "deleted\n" {
				t.Fatalf("delete table = %q, want deleted text", stdout.String())
			}
		})
	}

	if deleteCalls != 2 {
		t.Fatalf("DELETE calls = %d, want 2", deleteCalls)
	}
}
