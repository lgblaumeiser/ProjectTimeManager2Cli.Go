// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/auth"
)

func saveBookingTask6Credentials(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := auth.SaveCredentials(home+"/.ptm/credentials.json", auth.Credentials{AccessToken: "task6-token", AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
}

func TestBookingAliasesAndLBRelativeDay(t *testing.T) {
	saveBookingTask6Credentials(t)
	deleteCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/bookings":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7}`))
		case r.Method == http.MethodGet && r.URL.Path == "/bookings":
			got := r.URL.Query().Get("day")
			before := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
			after := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
			if got != before && got != after {
				t.Errorf("lb day query = %q, want resolved relative day %q", got, before)
			}
			_, _ = w.Write([]byte(`[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7}]`))
		case r.Method == http.MethodDelete && r.URL.Path == "/bookings/9":
			deleteCalls++
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch:
			_, _ = w.Write([]byte(`{"id":9,"bookingday":"2026-12-30","starttime":"10:00","activity":7}`))
		case r.Method == http.MethodPut:
			_, _ = w.Write([]byte(`[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","endtime":"09:30","activity":7}]`))
		default:
			t.Errorf("unexpected request = %s %s", r.Method, r.URL.RequestURI())
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	for _, command := range []string{"ab", "add_booking"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "--day", "2026-12-30", "--start", "09:00", "--activity", "7", "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s code=%d stderr=%q", command, code, stderr.String())
		}
	}
	for _, command := range []string{"lb", "list_bookings"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "--day", "-1", "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s code=%d stderr=%q", command, code, stderr.String())
		}
	}

	deleteTests := []struct {
		name     string
		args     []string
		wantJSON bool
	}{
		{name: "abbreviation JSON", args: []string{"db", "9", "--format=json"}, wantJSON: true},
		{name: "long name table", args: []string{"delete_booking", "9"}},
	}
	for _, tt := range deleteTests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := NewApp("test").Run(tt.args, &stdout, &stderr)
			if code != ExitSuccess {
				t.Fatalf("delete code=%d stderr=%q", code, stderr.String())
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

	for _, command := range []string{"cb", "change_booking"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "9", "--start", "10:00", "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s code=%d stderr=%q", command, code, stderr.String())
		}
	}
	for _, command := range []string{"br", "add_break"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "--day", "2026-12-30", "--start", "12:00", "--length", "30", "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s code=%d stderr=%q", command, code, stderr.String())
		}
	}
}
