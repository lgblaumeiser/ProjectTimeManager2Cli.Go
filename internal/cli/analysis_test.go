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

func saveAnalysisCredentials(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := auth.SaveCredentials(home+"/.ptm/credentials.json", auth.Credentials{AccessToken: "analysis-token", AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
}

func TestAnalysisAliasesRelativeMonthAndExclusiveEnd(t *testing.T) {
	saveAnalysisCredentials(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/analysis/hours" {
			t.Errorf("path = %q", r.URL.Path)
		}
		start := r.URL.Query().Get("startdate")
		end := r.URL.Query().Get("enddate")
		now := time.Now()
		month := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -1, 0)
		if start != month.Format("2006-01-02") || end != month.AddDate(0, 1, 0).Format("2006-01-02") {
			t.Errorf("month range = [%s,%s), want [%s,%s)", start, end, month.Format("2006-01-02"), month.AddDate(0, 1, 0).Format("2006-01-02"))
		}
		_, _ = w.Write([]byte(`[["2026-12-30","overlap","9","10"]]`))
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	for _, command := range []string{"ha", "hour_analysis"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "--month", "-1", "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s code=%d stderr=%q", command, code, stderr.String())
		}
		if stdout.String() != "[[\"2026-12-30\",\"overlap\",\"9\",\"10\"]]\n" {
			t.Fatalf("overlap JSON = %q", stdout.String())
		}
	}
}

func TestAnalysisRelativePeriodAndAliases(t *testing.T) {
	saveAnalysisCredentials(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantStart := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
		wantEnd := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
		if r.URL.Query().Get("startdate") != wantStart || r.URL.Query().Get("enddate") != wantEnd {
			t.Errorf("period = [%s,%s), want [%s,%s)", r.URL.Query().Get("startdate"), r.URL.Query().Get("enddate"), wantStart, wantEnd)
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	for _, command := range []string{"ac", "activities_analysis", "pa", "projects_analysis"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{command, "--period-start", "-30", "--period-end", "-1", "--format=json"}, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("%s code=%d stderr=%q", command, code, stderr.String())
		}
	}
}

func TestAnalysisAbsolutePeriod(t *testing.T) {
	saveAnalysisCredentials(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("startdate") != "2026-12-01" || r.URL.Query().Get("enddate") != "2026-12-31" {
			t.Errorf("period = [%s,%s), want [2026-12-01,2026-12-31)", r.URL.Query().Get("startdate"), r.URL.Query().Get("enddate"))
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"ha", "--period-start", "2026-12-01", "--period-end", "2026-12-31", "--format=json"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestAnalysisPeriodStartAlone(t *testing.T) {
	saveAnalysisCredentials(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wantStart := time.Now().AddDate(0, 0, -30).Format("2006-01-02")
		if r.URL.Query().Get("startdate") != wantStart {
			t.Errorf("startdate = %q, want %q", r.URL.Query().Get("startdate"), wantStart)
		}
		if _, present := r.URL.Query()["enddate"]; present {
			t.Errorf("enddate should be omitted, got %q", r.URL.Query().Get("enddate"))
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	t.Setenv("PTM_API_URL", server.URL)

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"ha", "--period-start", "-30", "--format=json"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}
