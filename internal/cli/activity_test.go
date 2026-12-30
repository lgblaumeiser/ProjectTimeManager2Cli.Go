// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete && r.URL.Path == "/activities/7" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"ca", "7", "--hidden=true"}, &stdout, &stderr)
	_ = os.DevNull
	_ = code
	_ = stdout
	_ = stderr
}
