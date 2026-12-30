// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/auth"
)

func saveInfrastructureCredentials(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := auth.SaveCredentials(home+"/.ptm/credentials.json", auth.Credentials{AccessToken: "infra-token", AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
}

func testBackupArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	entry, err := writer.Create("backup.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(entry, `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7,"comment":""}]}`)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBackupWritesExplicitOutputFile(t *testing.T) {
	saveInfrastructureCredentials(t)
	payload := testBackupArchive(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	output := filepath.Join(t.TempDir(), "backup.zip")
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"backup", "-o", output, "--format=json"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	got, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatal("backup output differs from server payload")
	}
}

func TestRestoreForce204(t *testing.T) {
	saveInfrastructureCredentials(t)
	payload := testBackupArchive(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/backup" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	archive := filepath.Join(t.TempDir(), "restore.zip")
	if err := os.WriteFile(archive, payload, 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"restore", archive, "--force", "--format=json"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if stdout.String() != "null\n" {
		t.Fatalf("restore JSON = %q, want null", stdout.String())
	}
}

func TestRestoreInvalidZIPRejectedBeforeRequest(t *testing.T) {
	saveInfrastructureCredentials(t)
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	archive := filepath.Join(t.TempDir(), "bad.zip")
	if err := os.WriteFile(archive, []byte("not a zip"), 0600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"restore", archive, "--force"}, &stdout, &stderr)
	if code != ExitOperational {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if calls != 0 {
		t.Fatalf("restore API calls = %d, want 0", calls)
	}
}

func TestLicensesPlaintextAndJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "MIT License notice")
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"licenses"}, &stdout, &stderr)
	if code != ExitSuccess || stdout.String() != "MIT License notice" {
		t.Fatalf("plaintext code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = NewApp("test").Run([]string{"licenses", "--format=json"}, &stdout, &stderr)
	if code != ExitSuccess || stdout.String() != "\"MIT License notice\"\n" {
		t.Fatalf("JSON code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestLicensesUsesInjectedAPIClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/licenses" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.RequestURI())
		}
		_, _ = io.WriteString(w, "injected notice")
	}))
	defer server.Close()

	app := NewApp("test")
	app.SetAPIClient(api.NewClient(server.URL, server.Client(), api.StaticTokenProvider("")))
	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"licenses"}, &stdout, &stderr)
	if code != ExitSuccess || stdout.String() != "injected notice" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestBackupRejectsInvalidPayloadBeforeWritingOutput(t *testing.T) {
	saveInfrastructureCredentials(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/zip")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("not a zip"))
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	output := filepath.Join(t.TempDir(), "backup.zip")
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"backup", "-o", output}, &stdout, &stderr)
	if code != ExitOperational {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("invalid backup output exists at %s", output)
	}
}
