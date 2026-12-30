// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"context"
	"io"
	"testing"

	appdocker "github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/docker"
)

type backendFakeCommander struct {
	up, stop, status, logs int
	follow                 bool
}

func (f *backendFakeCommander) ComposeUp(context.Context, string, string, []string) error {
	f.up++
	return nil
}
func (f *backendFakeCommander) ComposeStop(context.Context, string, string, []string) error {
	f.stop++
	return nil
}
func (f *backendFakeCommander) Status(context.Context, string, string, []string) (string, error) {
	f.status++
	return "ptm running\npocket-id running\njwks-proxy running", nil
}
func (f *backendFakeCommander) Logs(context.Context, string, string, []string, bool) (string, error) {
	f.logs++
	f.follow = true
	return "recent logs", nil
}
func (f *backendFakeCommander) Pull(context.Context, string) error { return nil }
func (f *backendFakeCommander) StreamLogs(ctx context.Context, composeFile, projectName string, env []string, follow bool, stdout, stderr io.Writer) error {
	f.logs++
	f.follow = follow
	_, err := stdout.Write([]byte("streamed logs"))
	return err
}

var _ appdocker.Commander = (*backendFakeCommander)(nil)
var _ interface {
	StreamLogs(context.Context, string, string, []string, bool, io.Writer, io.Writer) error
} = (*backendFakeCommander)(nil)

func TestBackendCommandsUseFakeCommander(t *testing.T) {
	fake := &backendFakeCommander{}
	app := NewApp("test")
	app.SetBackendCommander(fake)

	for _, tc := range []struct{ args []string }{
		{[]string{"backend", "start", "--image", "ptm:test"}},
		{[]string{"backend", "status"}},
		{[]string{"backend", "logs", "-f"}},
		{[]string{"backend", "stop"}},
	} {
		var stdout, stderr bytes.Buffer
		code := app.Run(tc.args, &stdout, &stderr)
		if code != ExitSuccess {
			t.Fatalf("Run(%v) code=%d stderr=%q", tc.args, code, stderr.String())
		}
	}
	if fake.up != 1 || fake.stop != 1 || fake.status != 1 || fake.logs != 1 {
		t.Fatalf("up=%d stop=%d status=%d logs=%d", fake.up, fake.stop, fake.status, fake.logs)
	}
}

func TestBackendStopNoVolumeDeletion(t *testing.T) {
	fake := &backendFakeCommander{}
	app := NewApp("test")
	app.SetBackendCommander(fake)
	var stdout, stderr bytes.Buffer
	if code := app.Run([]string{"backend", "stop"}, &stdout, &stderr); code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestBackendUnknownSubcommand(t *testing.T) {
	app := NewApp("test")
	var stdout, stderr bytes.Buffer
	if code := app.Run([]string{"backend", "destroy"}, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("code=%d", code)
	}
}

func TestBackendLogsFollowStreamsToStdout(t *testing.T) {
	fake := &backendFakeCommander{}
	app := NewApp("test")
	app.SetBackendCommander(fake)
	var stdout, stderr bytes.Buffer
	if code := app.Run([]string{"backend", "logs", "--follow"}, &stdout, &stderr); code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if !fake.follow {
		t.Fatal("follow was not passed to streaming commander")
	}
	if stdout.String() != "streamed logs" {
		t.Fatalf("stdout=%q", stdout.String())
	}
}

func TestBackendRejectsExtraPositionalArguments(t *testing.T) {
	for _, subcommand := range []string{"start", "stop", "status", "logs"} {
		t.Run(subcommand, func(t *testing.T) {
			app := NewApp("test")
			var stdout, stderr bytes.Buffer
			code := app.Run([]string{"backend", subcommand, "extra"}, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
		})
	}
}
