package cli

import (
	"bytes"
	"testing"
)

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
