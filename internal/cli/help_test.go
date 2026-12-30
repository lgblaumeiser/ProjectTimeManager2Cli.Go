package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunFormatsGlobalHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("1.2.3").Run([]string{"--help"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d", code, ExitSuccess)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	for _, want := range []string{"-h", "--help", "--format", "lb", "backend configure"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("help output missing %q: %q", want, stdout.String())
		}
	}
}

func TestShortHelpAndCommandHelp(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"lb", "--help"}, {"lb", "-h"}} {
		var stdout, stderr bytes.Buffer
		code := NewApp("test").Run(args, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("Run(%v) code = %d, want %d", args, code, ExitSuccess)
		}
		if stdout.Len() == 0 {
			t.Fatalf("Run(%v) stdout is empty", args)
		}
	}
}

func TestRejectsUnknownFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("test").Run([]string{"--format", "xml"}, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
}

func TestRunVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := NewApp("1.2.3").Run([]string{"--version"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("exit code = %d, want %d; stderr=%q", code, ExitSuccess, stderr.String())
	}
	if !strings.Contains(stdout.String(), "1.2.3") {
		t.Fatalf("version output = %q, want 1.2.3", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
}
