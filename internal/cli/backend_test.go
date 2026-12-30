// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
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

func TestBackendConfigureRequiresImageAndLeavesNoFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	fake := &backendFakeCommander{}
	app := NewApp("test")
	app.SetBackendCommander(fake)
	app.stdin = strings.NewReader("\n")

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".ptm", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected no config file, got err=%v", err)
	}
	if fake.up != 0 || fake.stop != 0 || fake.status != 0 || fake.logs != 0 {
		t.Fatalf("unexpected docker calls: up=%d stop=%d status=%d logs=%d", fake.up, fake.stop, fake.status, fake.logs)
	}
}

func TestBackendConfigureWritesConfigWithDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	fake := &backendFakeCommander{}
	app := NewApp("test")
	app.SetBackendCommander(fake)
	app.stdin = strings.NewReader("ghcr.io/example/ptm:1.2.3\n\n")

	working := t.TempDir()
	originalWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(working); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(originalWD)
	})

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	configPath := filepath.Join(home, ".ptm", "config.yaml")
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "backend_image: \"ghcr.io/example/ptm:1.2.3\"") {
		t.Fatalf("missing backend image in file: %q", text)
	}
	if !strings.Contains(text, "project_name: \"ptm\"") {
		t.Fatalf("missing default project name in file: %q", text)
	}
	if strings.Contains(text, "api_url") {
		t.Fatalf("unexpected non-backend fields in file: %q", text)
	}

	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("mode=%#o want %#o", got, os.FileMode(0600))
	}

	cfg, err := config.Load("")
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.BackendImage != "ghcr.io/example/ptm:1.2.3" {
		t.Fatalf("backend image=%q", cfg.BackendImage)
	}
	if cfg.ProjectName != "ptm" {
		t.Fatalf("project name=%q", cfg.ProjectName)
	}

	if _, err := os.Stat(filepath.Join(working, "compose.yaml")); !os.IsNotExist(err) {
		t.Fatalf("configure created compose.yaml unexpectedly: %v", err)
	}
	if fake.up != 0 || fake.stop != 0 || fake.status != 0 || fake.logs != 0 {
		t.Fatalf("unexpected docker calls: up=%d stop=%d status=%d logs=%d", fake.up, fake.stop, fake.status, fake.logs)
	}
}

func TestBackendConfigureRejectsInvalidProjectName(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	app := NewApp("test")
	app.stdin = strings.NewReader("ghcr.io/example/ptm:latest\nBad Name\n")

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".ptm", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected no config file, got err=%v", err)
	}
}

func TestBackendConfigureRejectsUnsafeImageValue(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	for _, input := range []string{
		"ghcr.io/example/ptm latest\nptm\n",
		"ghcr.io/example/\"ptm\"\nptm\n",
		"ghcr.io/example/'ptm'\nptm\n",
		"ghcr.io/example/ptm\\latest\nptm\n",
		"ghcr.io/example/ptm:\a\nptm\n",
	} {
		t.Run(strings.ReplaceAll(strings.TrimSpace(strings.SplitN(input, "\n", 2)[0]), "/", "_"), func(t *testing.T) {
			app := NewApp("test")
			app.stdin = strings.NewReader(input)

			var stdout, stderr bytes.Buffer
			code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("code=%d stderr=%q", code, stderr.String())
			}
			if _, err := os.Stat(filepath.Join(home, ".ptm", "config.yaml")); !os.IsNotExist(err) {
				t.Fatalf("expected no config file, got err=%v", err)
			}
		})
	}
}

func TestBackendConfigureRejectsImageWithInvisibleFormatCharacter(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	app := NewApp("test")
	app.stdin = strings.NewReader("ghcr.io/example/ptm:\u200btag\nptm\n")

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
	if code != ExitUsage {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, ".ptm", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected no config file, got err=%v", err)
	}
}

func TestBackendConfigureDoesNotOverwriteExistingFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	configPath := filepath.Join(home, ".ptm", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("backend_image: existing\nproject_name: existing\n")
	if err := os.WriteFile(configPath, original, 0600); err != nil {
		t.Fatal(err)
	}

	app := NewApp("test")
	app.stdin = strings.NewReader("ghcr.io/example/ptm:new\nptm\n")

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
	if code != ExitOperational {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "configuration destination already exists") {
		t.Fatalf("stderr=%q", stderr.String())
	}

	current, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(current) != string(original) {
		t.Fatalf("config changed: got=%q want=%q", string(current), string(original))
	}
}

func TestBackendConfigureChecksExistingDestinationBeforePrompt(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	configPath := filepath.Join(home, ".ptm", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("backend_image: existing\nproject_name: existing\n"), 0600); err != nil {
		t.Fatal(err)
	}

	app := NewApp("test")
	app.stdin = &failingReader{err: errors.New("stdin should not be read")}

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
	if code != ExitOperational {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "configuration destination already exists") {
		t.Fatalf("stderr=%q", stderr.String())
	}
}

func TestBackendConfigureClassifiesInputErrors(t *testing.T) {
	t.Run("image EOF means missing required value", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		app := NewApp("test")
		app.stdin = strings.NewReader("")

		var stdout, stderr bytes.Buffer
		code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
		if !strings.Contains(stderr.String(), "backend image is required") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})

	t.Run("image read failure is operational", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		app := NewApp("test")
		app.stdin = &failingReader{err: errors.New("read failed")}

		var stdout, stderr bytes.Buffer
		code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
		if code != ExitOperational {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
		if !strings.Contains(stderr.String(), "unable to read backend image") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})

	t.Run("project-name read failure is operational", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)

		app := NewApp("test")
		app.stdin = io.MultiReader(strings.NewReader("ghcr.io/example/ptm:latest\n"), &failingReader{err: errors.New("read failed")})

		var stdout, stderr bytes.Buffer
		code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
		if code != ExitOperational {
			t.Fatalf("code=%d stderr=%q", code, stderr.String())
		}
		if !strings.Contains(stderr.String(), "unable to read project name") {
			t.Fatalf("stderr=%q", stderr.String())
		}
	})
}

func TestBackendConfigureUsesCustomConfigPathAndRestrictiveMode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	customPath := filepath.Join(home, "custom", "nested", "config.yaml")
	app := NewApp("test")
	app.stdin = strings.NewReader("ghcr.io/example/ptm:latest\nmy_project\n")

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"--config", customPath, "backend", "configure"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	info, err := os.Stat(customPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0600 {
		t.Fatalf("mode=%#o want %#o", got, os.FileMode(0600))
	}

	dirInfo, err := os.Stat(filepath.Dir(customPath))
	if err != nil {
		t.Fatal(err)
	}
	if got := dirInfo.Mode().Perm(); got != 0700 {
		t.Fatalf("dir mode=%#o want %#o", got, os.FileMode(0700))
	}
}

func TestBackendConfigurePreservesExistingParentDirectoryMode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	parentDir := filepath.Join(home, "existing-parent")
	if err := os.MkdirAll(parentDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(parentDir, 0755); err != nil {
		t.Fatal(err)
	}

	app := NewApp("test")
	app.stdin = strings.NewReader("ghcr.io/example/ptm:latest\nmy_project\n")

	configPath := filepath.Join(parentDir, "config.yaml")
	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"--config", configPath, "backend", "configure"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	dirInfo, err := os.Stat(parentDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirInfo.Mode().Perm(); got != 0755 {
		t.Fatalf("existing dir mode changed: got=%#o want %#o", got, os.FileMode(0755))
	}
}

func TestBackendConfigureQuotesYAMLSpecialScalars(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	app := NewApp("test")
	app.stdin = strings.NewReader("#x\nnull\n")

	configPath := filepath.Join(home, ".ptm", "config.yaml")
	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"backend", "configure"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "backend_image: \"#x\"") {
		t.Fatalf("backend_image should be quoted for YAML safety: %q", text)
	}
	if !strings.Contains(text, "project_name: \"null\"") {
		t.Fatalf("project_name should be quoted for YAML safety: %q", text)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BackendImage != "#x" {
		t.Fatalf("backend image=%q", cfg.BackendImage)
	}
	if cfg.ProjectName != "null" {
		t.Fatalf("project name=%q", cfg.ProjectName)
	}
}

func TestBackendConfigureExpandsHomePrefixInConfigPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	app := NewApp("test")
	app.stdin = strings.NewReader("ghcr.io/example/ptm:latest\nptm\n")

	var stdout, stderr bytes.Buffer
	code := app.Run([]string{"--config", "~/.ptm/custom-config.yaml", "backend", "configure"}, &stdout, &stderr)
	if code != ExitSuccess {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}

	if _, err := os.Stat(filepath.Join(home, ".ptm", "custom-config.yaml")); err != nil {
		t.Fatalf("expected expanded file under HOME: %v", err)
	}
}

type failingReader struct {
	err error
}

func (r *failingReader) Read(_ []byte) (int, error) {
	return 0, r.err
}
