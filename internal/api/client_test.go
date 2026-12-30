// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package api

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const validBackupJSON = `{"version":1,"activities":[],"bookings":[]}`

type testTokenProvider struct{}

func (testTokenProvider) AccessToken(context.Context) (string, error) {
	return "secret-access-token", nil
}

type failingTokenProvider struct{}

func (failingTokenProvider) AccessToken(context.Context) (string, error) {
	return "", errors.New("refresh failed")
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
	archive := makeBackupZIP(t, map[string]string{"backup.json": validBackupJSON})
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

func TestBackupAndRestoreCorruptZip(t *testing.T) {
	archive := []byte("PK\x03\x04backup")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(archive)
			return
		}
		t.Fatal("corrupt restore archive reached server")
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client(), testTokenProvider{})
	if _, err := client.Backup(context.Background()); err == nil {
		t.Fatal("corrupt backup ZIP accepted")
	}
	if err := client.Restore(context.Background(), io.LimitReader(strings.NewReader(string(archive)), MaxRestoreBytes+1)); err == nil {
		t.Fatal("corrupt restore ZIP accepted")
	}
}

func TestSafeHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = io.WriteString(w, "unexpected error")
	}))
	defer server.Close()

	_, err := NewClient(server.URL, server.Client(), testTokenProvider{}).ListActivities(context.Background())
	var httpErr *HTTPError
	if !AsHTTPError(err, &httpErr) {
		t.Fatalf("error = %T %v", err, err)
	}
	if httpErr.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status code = %d", httpErr.StatusCode)
	}
	if httpErr.Message != "unexpected error" {
		t.Fatalf("message = %q", httpErr.Message)
	}
}

func TestProviderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "unauthorized")
	}))
	defer server.Close()

	client := NewClient(server.URL, server.Client(), testTokenProvider{})
	_, err := client.ListActivities(context.Background())
	if err == nil {
		t.Fatal("expected error from provider")
	}
	var httpErr *HTTPError
	if !AsHTTPError(err, &httpErr) {
		t.Fatalf("error = %T %v", err, err)
	}
	if httpErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status code = %d", httpErr.StatusCode)
	}
	if httpErr.Message != "unauthorized" {
		t.Fatalf("message = %q", httpErr.Message)
	}
}

func makeBackupZIP(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestActivityAndBookingMutationsContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-access-token" {
			t.Fatal("bearer authorization missing")
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/activities":
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/activities/7":
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"id":7,"projectName":"PTM","activityName":"Review","projectId":"P","activityId":"A","hidden":false}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/activities/7":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/bookings":
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"id":9,"bookingday":"2026-12-30","starttime":"09:00","endtime":"10:00","activity":7}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/bookings/9":
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"id":9,"bookingday":"2026-12-30","starttime":"10:00","endtime":"11:00","activity":7}`)
		case r.Method == http.MethodDelete && r.URL.Path == "/bookings/9":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/bookings":
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","endtime":"09:30","activity":7}]`)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
		}
	}))
	defer server.Close()
	client := NewClient(server.URL, server.Client(), testTokenProvider{})

	if _, err := client.CreateActivity(context.Background(), NewActivityData{ProjectName: "PTM", ActivityName: "Coding", ProjectId: "P", ActivityId: "A"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ChangeActivity(context.Background(), 7, ChangeActivityData{}); err != nil {
		t.Fatal(err)
	}
	if deleted, err := client.DeleteActivity(context.Background(), 7); err != nil || !deleted {
		t.Fatalf("delete activity: deleted=%v err=%v", deleted, err)
	}
	if _, err := client.CreateBooking(context.Background(), NewBookingData{Bookingday: "2026-12-30", Starttime: "09:00", Activity: 7}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.ChangeBooking(context.Background(), 9, ChangedBookingData{}); err != nil {
		t.Fatal(err)
	}
	if deleted, err := client.DeleteBooking(context.Background(), 9); err != nil || !deleted {
		t.Fatalf("delete booking: deleted=%v err=%v", deleted, err)
	}
	if _, err := client.AddBreak(context.Background(), AddBreak{Breakday: "2026-12-30", Breakstart: "12:00", Breaklength: 30}); err != nil {
		t.Fatal(err)
	}
}

func TestGetActivityAndGetBookingContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/activities/7":
			_, _ = io.WriteString(w, `{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}`)
		case "/bookings/9":
			_, _ = io.WriteString(w, `{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7}`)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL, server.Client(), testTokenProvider{})
	if _, err := client.GetActivity(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetBooking(context.Background(), 9); err != nil {
		t.Fatal(err)
	}
}

func TestAnalysisNamesAndParametersContract(t *testing.T) {
	for _, analyzer := range []string{"hours", "activities", "projects"} {
		t.Run(analyzer, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/analysis/"+analyzer {
					t.Fatalf("unexpected request: %s %s", r.Method, r.URL.String())
				}
				if r.URL.Query().Get("startdate") != "2026-12-01" || r.URL.Query().Get("enddate") != "2026-12-31" {
					t.Fatalf("analysis params = %q", r.URL.RawQuery)
				}
				_, _ = io.WriteString(w, `[["row","value"]]`)
			}))
			defer server.Close()
			got, err := NewClient(server.URL, server.Client(), testTokenProvider{}).RunAnalysis(context.Background(), analyzer, "2026-12-01", "2026-12-31")
			if err != nil || len(got) != 1 {
				t.Fatalf("analysis = %#v, err=%v", got, err)
			}
		})
	}
}

func TestNotFoundContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "missing")
	}))
	defer server.Close()
	client := NewClient(server.URL, server.Client(), testTokenProvider{})
	operations := []func() error{
		func() error { _, err := client.GetActivity(context.Background(), 404); return err },
		func() error { _, err := client.GetBooking(context.Background(), 404); return err },
		func() error { _, err := client.DeleteActivity(context.Background(), 404); return err },
		func() error { _, err := client.DeleteBooking(context.Background(), 404); return err },
	}
	for _, operation := range operations {
		err := operation()
		var httpErr *HTTPError
		if !AsHTTPError(err, &httpErr) || httpErr.StatusCode != http.StatusNotFound {
			t.Fatalf("404 error = %#v", err)
		}
	}
}

func TestSanitizeHTTPErrorBoundsLength(t *testing.T) {
	err := &HTTPError{
		StatusCode: http.StatusBadRequest,
		Message:    strings.Repeat("x", 2048),
		Operation:  strings.Repeat("y", 2048),
	}
	SanitizeHTTPError(err)
	if len(err.Message) > 1024 {
		t.Fatalf("sanitized HTTPError message length = %d", len(err.Message))
	}
	if len(err.Operation) > 1024 {
		t.Fatalf("sanitized HTTPError operation length = %d", len(err.Operation))
	}
}

func TestSanitizeHTTPErrorSecretPatterns(t *testing.T) {
	patterns := []string{
		"password=abc",
		"api_key=abc",
		"apikey=abc",
		"private_key=abc",
		"credentials=abc",
		"client_secret=abc",
		"access_token=abc",
		"refresh_token=abc",
	}
	for _, pattern := range patterns {
		t.Run(pattern, func(t *testing.T) {
			err := &HTTPError{StatusCode: http.StatusUnauthorized, Message: pattern, Operation: "getActivities"}
			SanitizeHTTPError(err)
			if err.Message != "401 Unauthorized" {
				t.Fatalf("sensitive HTTPError message exposed: %q", err.Message)
			}
		})
	}
}

func TestHTTPErrorRejectsUnsafeMessages(t *testing.T) {
	bodies := []string{"", "  ", "invalid\r\nAuthorization: Bearer secret", "Authorization: Bearer secret", strings.Repeat("x", int(MaxTextBytes)+1)}
	for _, body := range bodies {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, body)
		}))
		_, err := NewClient(server.URL, server.Client(), testTokenProvider{}).ListActivities(context.Background())
		server.Close()
		var httpErr *HTTPError
		if !AsHTTPError(err, &httpErr) {
			t.Fatalf("error = %T %v", err, err)
		}
		if strings.Contains(httpErr.Message, "Authorization") || strings.Contains(httpErr.Message, "Bearer") || strings.Contains(httpErr.Message, "secret") || strings.ContainsAny(httpErr.Message, "\r\n\t") {
			t.Fatalf("unsafe HTTPError message = %q", httpErr.Message)
		}
		if len(httpErr.Message) > 1024 {
			t.Fatalf("HTTPError message length = %d", len(httpErr.Message))
		}
	}
}

func TestHTTPErrorRejectsCredentialPatterns(t *testing.T) {
	bodies := []string{
		"access_token=abc",
		"refresh token abc",
		"jwt eyJhbGciOi",
		"Bearer secret-value",
		"Authorization: Basic abc",
		"Cookie: session=abc",
		"set-cookie: session=abc",
		"client secret=abc",
		"password=abc",
		"api_key=abc",
		"apikey=abc",
		"private_key=abc",
		"credentials=abc",
		"client_secret=abc",
		"refresh_token=abc",
		"safe text\x00hidden",
		"safe text\r\nhidden",
	}
	for _, body := range bodies {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, body)
			}))
			defer server.Close()
			_, err := NewClient(server.URL, server.Client(), testTokenProvider{}).ListActivities(context.Background())
			var httpErr *HTTPError
			if !AsHTTPError(err, &httpErr) {
				t.Fatalf("error = %T %v", err, err)
			}
			if httpErr.Message != "401 Unauthorized" {
				t.Fatalf("suspected credential response exposed body: %q", httpErr.Message)
			}
		})
	}
}

func TestBackupJSONAndRegularFileValidation(t *testing.T) {
	valid := `{"version":1,"activities":[],"bookings":[]}`
	invalidJSON := map[string]string{
		"malformed":            `{`,
		"not object":           `[]`,
		"wrong version":        `{"version":2,"activities":[],"bookings":[]}`,
		"missing version":      `{"activities":[],"bookings":[]}`,
		"activities not array": `{"version":1,"activities":{},"bookings":[]}`,
		"activities null":      `{"version":1,"activities":null,"bookings":[]}`,
		"missing activities":   `{"version":1,"bookings":[]}`,
		"missing bookings":     `{"version":1,"activities":[]}`,
		"bookings not array":   `{"version":1,"activities":[],"bookings":{}}`,
		"bookings null":        `{"version":1,"activities":[],"bookings":null}`,
		"wrong activity type":  `{"version":1,"activities":[1],"bookings":[]}`,
		"wrong booking type":   `{"version":1,"activities":[],"bookings":[false]}`,
		"duplicate key":        `{"version":1,"activities":[],"activities":[],"bookings":[]}`,
		"trailing data":        `{"version":1,"activities":[],"bookings":[]} trailing`,
	}
	for name, content := range invalidJSON {
		t.Run(name, func(t *testing.T) {
			archive := makeBackupZIP(t, map[string]string{"backup.json": content})
			if err := validateBackupZIP(archive, MaxBackupBytes); err == nil {
				t.Fatalf("invalid backup.json accepted: %s", content)
			}
			if err := ValidateBackupJSON([]byte(content)); err == nil {
				t.Fatalf("invalid backup JSON accepted by standalone validator: %s", content)
			}
		})
	}

	archive := makeBackupZIP(t, map[string]string{"backup.json": valid})
	if err := validateBackupZIP(archive, MaxBackupBytes); err != nil {
		t.Fatalf("valid backup.json rejected: %v", err)
	}
	if err := ValidateBackupJSON([]byte(valid)); err != nil {
		t.Fatalf("valid backup JSON rejected by standalone validator: %v", err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	header := &zip.FileHeader{Name: "backup.json", Method: zip.Store}
	header.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, valid); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := validateBackupZIP(buf.Bytes(), MaxBackupBytes); err == nil {
		t.Fatal("non-regular backup.json accepted")
	}
}

func TestProviderRefreshFailurePreventsMutations(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client := NewClient(server.URL, server.Client(), failingTokenProvider{})
	validZIP := makeBackupZIP(t, map[string]string{"backup.json": validBackupJSON})

	operations := []func() error{
		func() error { _, err := client.CreateActivity(context.Background(), NewActivityData{}); return err },
		func() error {
			_, err := client.ChangeActivity(context.Background(), 7, ChangeActivityData{})
			return err
		},
		func() error { _, err := client.DeleteActivity(context.Background(), 7); return err },
		func() error { _, err := client.CreateBooking(context.Background(), NewBookingData{}); return err },
		func() error {
			_, err := client.ChangeBooking(context.Background(), 9, ChangedBookingData{})
			return err
		},
		func() error { _, err := client.DeleteBooking(context.Background(), 9); return err },
		func() error { _, err := client.AddBreak(context.Background(), AddBreak{}); return err },
		func() error { return client.Restore(context.Background(), validZIP) },
	}
	for _, operation := range operations {
		err := operation()
		var httpErr *HTTPError
		if !AsHTTPError(err, &httpErr) || httpErr.StatusCode != http.StatusUnauthorized {
			t.Fatalf("provider failure error = %#v", err)
		}
	}
	if called {
		t.Fatal("provider refresh failure reached HTTP server")
	}
}

func TestBackupRequiresValidZIPWithBackupJSON(t *testing.T) {
	invalid := []byte("not a zip")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(invalid)
	}))
	defer server.Close()
	if _, err := NewClient(server.URL, server.Client(), testTokenProvider{}).Backup(context.Background()); err == nil {
		t.Fatal("invalid backup ZIP accepted")
	}

	valid := makeBackupZIP(t, map[string]string{"backup.json": validBackupJSON})
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(valid)
	}))
	defer server.Close()
	got, err := NewClient(server.URL, server.Client(), testTokenProvider{}).Backup(context.Background())
	if err != nil || !bytes.Equal(got, valid) {
		t.Fatalf("backup = %q, err=%v", got, err)
	}
}

func TestRestoreValidatesZIPBeforeUpload(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	client := NewClient(server.URL, server.Client(), testTokenProvider{})

	for name, archive := range map[string][]byte{
		"not zip":       []byte("not a zip"),
		"wrong entry":   makeBackupZIP(t, map[string]string{"other.json": `{}`}),
		"extra entries": makeBackupZIP(t, map[string]string{"backup.json": `{}`, "extra": "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			if err := client.Restore(context.Background(), archive); err == nil {
				t.Fatal("invalid restore archive accepted")
			}
		})
	}
	if called {
		t.Fatal("invalid restore archive reached server")
	}

	valid := makeBackupZIP(t, map[string]string{"backup.json": validBackupJSON})
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || !bytes.Equal(body, valid) {
			t.Fatalf("restore body = %q, err=%v", body, err)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	if err := client.Restore(context.Background(), valid); err != nil {
		t.Fatal(err)
	}
}

func TestForbiddenContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, "forbidden")
	}))
	defer server.Close()

	_, err := NewClient(server.URL, server.Client(), testTokenProvider{}).ListActivities(context.Background())
	var httpErr *HTTPError
	if !AsHTTPError(err, &httpErr) {
		t.Fatalf("error = %T %v", err, err)
	}
	if httpErr.StatusCode != http.StatusForbidden {
		t.Fatalf("status code = %d", httpErr.StatusCode)
	}
	if httpErr.Message != "403 Forbidden" && httpErr.Message != "forbidden" {
		t.Fatalf("403 message = %q", httpErr.Message)
	}
	if httpErr.Operation != "getActivities" {
		t.Fatalf("operation = %q", httpErr.Operation)
	}
}

func TestBackupJSONElementsValidation(t *testing.T) {
	validElements := `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7}]}`
	invalidElements := map[string]string{
		"activity missing id":            `{"version":1,"activities":[{"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[]}`,
		"activity missing project name":  `{"version":1,"activities":[{"id":7,"activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[]}`,
		"activity missing activity name": `{"version":1,"activities":[{"id":7,"projectName":"PTM","projectId":"P","activityId":"A","hidden":false}],"bookings":[]}`,
		"activity missing project id":    `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","activityId":"A","hidden":false}],"bookings":[]}`,
		"activity missing activity id":   `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","hidden":false}],"bookings":[]}`,
		"activity missing hidden":        `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A"}],"bookings":[]}`,
		"booking missing id":             `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"bookingday":"2026-12-30","starttime":"09:00","activity":7}]}`,
		"booking missing day":            `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"starttime":"09:00","activity":7}]}`,
		"booking missing start":          `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","activity":7}]}`,
		"booking missing activity":       `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00"}]}`,
		"booking unknown activity":       `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":8}]}`,
	}
	for name, content := range invalidElements {
		t.Run(name, func(t *testing.T) {
			archive := makeBackupZIP(t, map[string]string{"backup.json": content})
			if err := validateBackupZIP(archive, MaxBackupBytes); err == nil {
				t.Fatalf("invalid backup element accepted: %s", content)
			}
		})
	}
	if err := validateBackupZIP(makeBackupZIP(t, map[string]string{"backup.json": validElements}), MaxBackupBytes); err != nil {
		t.Fatalf("valid typed backup.json rejected: %v", err)
	}
}

func TestBackupJSONFullRestoreValidation(t *testing.T) {
	valid := `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","endtime":"10:00","activity":7,"comment":""}]}`
	invalid := map[string]string{
		"duplicate activity id": `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false},{"id":7,"projectName":"PTM","activityName":"Other","projectId":"P","activityId":"B","hidden":false}],"bookings":[]}`,
		"duplicate booking id":  `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7,"comment":""},{"id":9,"bookingday":"2026-12-31","starttime":"09:00","activity":7,"comment":""}]}`,
		"invalid booking date":  `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-02-30","starttime":"09:00","activity":7,"comment":""}]}`,
		"invalid start time":    `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"25:00","activity":7,"comment":""}]}`,
		"invalid end time":      `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","endtime":"24:01","activity":7,"comment":""}]}`,
	}
	if err := validateBackupZIP(makeBackupZIP(t, map[string]string{"backup.json": valid}), MaxBackupBytes); err != nil {
		t.Fatalf("valid full backup rejected: %v", err)
	}
	for name, content := range invalid {
		t.Run(name, func(t *testing.T) {
			archive := makeBackupZIP(t, map[string]string{"backup.json": content})
			if err := validateBackupZIP(archive, MaxBackupBytes); err == nil {
				t.Fatalf("invalid full backup accepted: %s", content)
			}
		})
	}

	bookingWithoutOptionalFields := `{"version":1,"activities":[{"id":7,"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"C","hidden":false}],"bookings":[{"id":9,"bookingday":"2026-12-30","starttime":"09:00","activity":7}]}`
	if err := ValidateBackupJSON([]byte(bookingWithoutOptionalFields)); err != nil {
		t.Fatalf("booking without optional endtime/comment rejected: %v", err)
	}
}

func TestValidateBackupZIPExport(t *testing.T) {
	valid := makeBackupZIP(t, map[string]string{"backup.json": `{"version":1,"activities":[],"bookings":[]}`})
	if err := ValidateBackupZIP(valid); err != nil {
		t.Fatalf("valid backup rejected: %v", err)
	}
	if err := ValidateBackupZIP([]byte("not a zip")); err == nil {
		t.Fatal("invalid backup accepted")
	}
}
