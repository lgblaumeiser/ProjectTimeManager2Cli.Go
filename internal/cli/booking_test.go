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
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/bookings":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7}`))
		case r.Method == http.MethodGet && r.URL.Path == "/bookings":
			if r.URL.Query().Get("day") == "" {
				t.Errorf("missing day")
			}
			_, _ = w.Write([]byte(`[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7}]`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPatch:
			_, _ = w.Write([]byte(`{"id":9,"bookingday":"2026-12-30","starttime":"10:00","activity":7}`))
		case r.Method == http.MethodPut:
			_, _ = w.Write([]byte(`[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","endtime":"09:30","activity":7}]`))
		default:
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
	for _, command := range []string{"db", "delete_booking"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "9", "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s code=%d stderr=%q", command, code, stderr.String())
		}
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
