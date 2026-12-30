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

func TestRunAcceptsSeparateRelativeDateOptions(t *testing.T) {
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
