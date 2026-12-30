package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/auth"
)

func setupLBTestServer(t *testing.T) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[]`))
	}))
	t.Cleanup(server.Close)
	t.Setenv("PTM_API_URL", server.URL)
}

func TestRunUnknownCommandReturnsUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"unknown"}, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("stderr is empty")
	}
}

func TestRunRejectsEqualsDateSyntax(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"lb", "--day=-1"}, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
}

func TestRunAcceptsSeparateDateValue(t *testing.T) {
	setupLBTestServer(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	if err := auth.SaveCredentials(path, auth.Credentials{AccessToken: "test-token", AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"lb", "--day", "-1"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, ExitSuccess, stderr.String())
	}
}

func TestRunFormatSelectionKeepsJSONOutOfErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"--format=json", "unknown"}, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("stderr is empty")
	}
}

func TestExitCodes(t *testing.T) {
	if ExitSuccess != 0 || ExitOperational != 1 || ExitUsage != 2 || ExitAuth != 3 || ExitBackend != 4 {
		t.Fatalf("unexpected exit codes: %d %d %d %d %d", ExitSuccess, ExitOperational, ExitUsage, ExitAuth, ExitBackend)
	}
}

func TestRunAcceptsSeparateRelativeDateOptions(t *testing.T) {
	setupLBTestServer(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	if err := auth.SaveCredentials(path, auth.Credentials{AccessToken: "test-token", AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		args []string
	}{
		{name: "day", args: []string{"lb", "--day", "-1"}},
		{name: "month", args: []string{"lb", "--month", "-1"}},
		{name: "period start", args: []string{"lb", "--period-start", "-30"}},
		{name: "period end", args: []string{"lb", "--period-end", "-1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := NewApp("test").Run(tt.args, &stdout, &stderr)
			if code != ExitSuccess {
				t.Fatalf("exit code = %d, want %d; stderr=%q", code, ExitSuccess, stderr.String())
			}
		})
	}
}

func TestRunRejectsEqualsSyntaxForAllDateOptions(t *testing.T) {
	for _, arg := range []string{"--day=-1", "--month=-1", "--period-start=-30", "--period-end=-1", "-d=-1", "-m=-1", "-s=-30", "-e=-1"} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run([]string{"lb", arg}, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%q) exit code = %d, want %d", arg, code, ExitUsage)
		}
	}
}

func TestRunRejectsConflictingDateShortcuts(t *testing.T) {
	tests := [][]string{
		{"lb", "--day", "-1", "--month", "-1"},
		{"lb", "--day", "-1", "--week", "-1"},
		{"lb", "--month", "-1", "--period-start", "-30"},
		{"lb", "--day", "-1", "--period-end", "-1"},
		{"lb", "--week", "-1", "--period-start", "-30"},
	}

	for _, args := range tests {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run(args, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%v) exit code = %d, want %d; stderr=%q", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestRunRejectsNegativeWeekValue(t *testing.T) {
	for _, args := range [][]string{{"lb", "--week", "-1"}, {"lb", "-w", "-1"}} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run(args, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%v) exit code = %d, want %d; stderr=%q", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestRunLoginStatus(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"status"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, ExitSuccess, stderr.String())
	}
	if !strings.Contains(strings.ToLower(stdout.String()), "logged out") && !strings.Contains(strings.ToLower(stdout.String()), "login required") {
		t.Fatalf("standalone status did not report logged out: %q", stdout.String())
	}
}

func TestRunLogout(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"logout"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, ExitSuccess, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Logged out") {
		t.Fatal("expected logout message in stdout")
	}
}

func TestRunMissingTokenOutput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"lb"}, &stdout, &stderr)
	if code != ExitAuth {
		t.Fatalf("exit code = %d, want %d", code, ExitAuth)
	}
	if !strings.Contains(stderr.String(), "login required") {
		t.Fatal("expected login-required guidance in stderr")
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want no token output", stdout.String())
	}
}

func TestRunWithTokenFile(t *testing.T) {
	setupLBTestServer(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	secret := "testtoken-never-print"
	if err := auth.SaveCredentials(path, auth.Credentials{AccessToken: secret, AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"lb"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, ExitSuccess, stderr.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), secret) {
		t.Fatal("lb printed an access token")
	}
}

func TestRunWithInvalidTokenFile(t *testing.T) {
	setupLBTestServer(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	if err := auth.SaveCredentials(path, auth.Credentials{AccessToken: "invalidtoken"}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"lb"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, ExitSuccess, stderr.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), "invalidtoken") {
		t.Fatal("lb printed credential data")
	}
}

func TestRunHelpCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"help"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d", code, ExitSuccess)
	}
	if stdout.Len() == 0 {
		t.Fatal("stdout is empty")
	}
}

func TestLoginStatusAndLogoutNeverPrintTokens(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	secretAccess := "access-secret-never-print"
	secretRefresh := "refresh-secret-never-print"
	if err := auth.SaveCredentials(path, auth.Credentials{Issuer: "https://id.example", ClientID: "ptm-cli", AccessToken: secretAccess, RefreshToken: secretRefresh, AccessExpiry: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"login", "status"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("login status exit = %d, stderr=%q", code, stderr.String())
	}
	combined := stdout.String() + stderr.String()
	if strings.Contains(combined, secretAccess) || strings.Contains(combined, secretRefresh) {
		t.Fatal("login status printed a token")
	}
	if !strings.Contains(strings.ToLower(stdout.String()), "logged in") {
		t.Fatalf("login status output = %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = NewApp("test").Run([]string{"logout"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("logout exit = %d, stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("logout did not delete credentials")
	}
}

func TestProtectedLBVariantsRequireCredentials(t *testing.T) {
	for _, command := range []string{"lb", "list_bookings"} {
		t.Run(command, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			var stdout, stderr bytes.Buffer
			code := NewApp("test").Run([]string{command}, &stdout, &stderr)
			if code != ExitAuth {
				t.Fatalf("Run(%q) exit code = %d, want %d", command, code, ExitAuth)
			}
			if !strings.Contains(strings.ToLower(stderr.String()), "login required") {
				t.Fatalf("Run(%q) stderr = %q, want login guidance", command, stderr.String())
			}
			if stdout.Len() != 0 {
				t.Fatalf("Run(%q) stdout = %q, want empty", command, stdout.String())
			}
		})
	}
}

func TestProtectedLBVariantWithExpiredRefreshRequiresLogin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	secret := "expired-access-never-print"
	if err := auth.SaveCredentials(path, auth.Credentials{
		AccessToken:   secret,
		RefreshToken:  "expired-refresh",
		AccessExpiry:  time.Now().Add(-time.Hour),
		RefreshExpiry: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"lb", "--day", "-1"}, &stdout, &stderr)
	if code != ExitAuth {
		t.Fatalf("exit code = %d, want %d", code, ExitAuth)
	}
	if !strings.Contains(strings.ToLower(stderr.String()), "login required") {
		t.Fatalf("stderr = %q, want login guidance", stderr.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), secret) {
		t.Fatal("lb printed credential data")
	}
}

func TestProtectedLBWithValidAccessAndExpiredRefreshRequiresLogin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".ptm", "credentials.json")
	secret := "valid-access-never-print"
	if err := auth.SaveCredentials(path, auth.Credentials{
		AccessToken:   secret,
		RefreshToken:  "expired-refresh",
		AccessExpiry:  time.Now().Add(time.Hour),
		RefreshExpiry: time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"lb", "--day", "-1"}, &stdout, &stderr)
	if code != ExitAuth {
		t.Fatalf("exit code = %d, want %d", code, ExitAuth)
	}
	if !strings.Contains(strings.ToLower(stderr.String()), "login required") {
		t.Fatalf("stderr = %q, want login guidance", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want no API output", stdout.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), secret) {
		t.Fatal("lb printed credential data")
	}
}

func TestLBValidationPrecedesCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	tests := []struct {
		name string
		args []string
		want int
	}{
		{name: "help", args: []string{"lb", "--help"}, want: ExitSuccess},
		{name: "equals syntax", args: []string{"lb", "--day=-1"}, want: ExitUsage},
		{name: "missing value", args: []string{"lb", "--day"}, want: ExitUsage},
		{name: "invalid value", args: []string{"lb", "--day", "yesterday"}, want: ExitUsage},
		{name: "conflict", args: []string{"lb", "--day", "-1", "--month", "2026-01"}, want: ExitUsage},
		{name: "unknown option", args: []string{"lb", "--bogus"}, want: ExitUsage},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := NewApp("test").Run(tt.args, &stdout, &stderr)
			if code != tt.want {
				t.Fatalf("exit code = %d, want %d; stderr=%q", code, tt.want, stderr.String())
			}
			if strings.Contains(strings.ToLower(stderr.String()), "login required") {
				t.Fatalf("validation stderr = %q, credentials were checked first", stderr.String())
			}
			if tt.want == ExitSuccess && !strings.Contains(stdout.String(), "Usage:") {
				t.Fatalf("help stdout = %q, want lb help", stdout.String())
			}
		})
	}
}
