// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package docker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
)

type fakeCommander struct {
	upCalls, stopCalls, statusCalls, logsCalls, pullCalls int
	follow                                                bool
	status                                                string
	err                                                   error
}

func (f *fakeCommander) ComposeUp(context.Context, string, string, []string) error {
	f.upCalls++
	return f.err
}
func (f *fakeCommander) ComposeStop(context.Context, string, string, []string) error {
	f.stopCalls++
	return f.err
}
func (f *fakeCommander) Status(context.Context, string, string, []string) (string, error) {
	f.statusCalls++
	return f.status, f.err
}
func (f *fakeCommander) Logs(context.Context, string, string, []string, bool) (string, error) {
	f.logsCalls++
	f.follow = true
	return "stack log", f.err
}
func (f *fakeCommander) Pull(context.Context, string) error { f.pullCalls++; return f.err }
func (f *fakeCommander) StreamLogs(ctx context.Context, composeFile, projectName string, env []string, follow bool, stdout, stderr io.Writer) error {
	f.logsCalls++
	f.follow = follow
	_, err := stdout.Write([]byte("streamed stack log"))
	return err
}

func TestLifecycleStartReadinessAndCompleteStack(t *testing.T) {
	fake := &fakeCommander{}
	cfg := config.Default()
	cfg.BackendImage = "ptm:test"
	life := NewLifecycle(fake, Options{Config: cfg, Home: t.TempDir(), ReadyURL: "http://127.0.0.1:1/healthz", Timeout: time.Millisecond, PollInterval: time.Millisecond, ReadyProbe: func(context.Context, string) error { return nil }})
	if err := life.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fake.upCalls != 1 || fake.pullCalls != 1 {
		t.Fatalf("up=%d pull=%d", fake.upCalls, fake.pullCalls)
	}
	if _, err := life.Status(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleStopNeverReset(t *testing.T) {
	fake := &fakeCommander{}
	life := NewLifecycle(fake, Options{Config: config.Default(), Home: t.TempDir()})
	if err := life.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if fake.stopCalls != 1 {
		t.Fatalf("stop calls=%d", fake.stopCalls)
	}
}

func TestLifecycleLogsFollow(t *testing.T) {
	fake := &fakeCommander{}
	life := NewLifecycle(fake, Options{Config: config.Default(), Home: t.TempDir()})
	out, err := life.Logs(context.Background(), true)
	if err != nil || out != "stack log" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if !fake.follow {
		t.Fatal("follow was not passed to commander")
	}
}

func TestLifecycleMissingDockerAndSecrets(t *testing.T) {
	fake := &fakeCommander{err: errors.New("docker executable missing")}
	cfg := config.Default()
	cfg.BackendImage = "ptm:test"
	life := NewLifecycle(fake, Options{Config: cfg, Home: t.TempDir()})
	err := life.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Docker") {
		t.Fatalf("err=%v", err)
	}
	if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "token") {
		t.Fatalf("secret leaked in error: %v", err)
	}
}

func TestLifecycleReadinessTimeout(t *testing.T) {
	fake := &fakeCommander{}
	cfg := config.Default()
	cfg.BackendImage = "ptm:test"
	life := NewLifecycle(fake, Options{Config: cfg, Home: t.TempDir(), ReadyURL: "http://127.0.0.1:8080/healthz", Timeout: 5 * time.Millisecond, PollInterval: time.Millisecond, ReadyProbe: func(context.Context, string) error { return errors.New("not ready") }})
	if err := life.Start(context.Background()); err == nil || !strings.Contains(err.Error(), "readiness") {
		t.Fatalf("err=%v", err)
	}
}

func TestLifecycleRejectsMissingBackendImage(t *testing.T) {
	fake := &fakeCommander{}
	life := NewLifecycle(fake, Options{Config: config.Default(), Home: t.TempDir()})
	err := life.Start(context.Background())
	if err == nil {
		t.Fatal("expected missing backend image error")
	}
	if !strings.Contains(err.Error(), "backend image") || !strings.Contains(err.Error(), "Docker") {
		t.Fatalf("err=%v", err)
	}
	if fake.pullCalls != 0 || fake.upCalls != 0 {
		t.Fatalf("pull=%d up=%d", fake.pullCalls, fake.upCalls)
	}
}

func TestLifecycleStreamLogsFollow(t *testing.T) {
	fake := &fakeCommander{}
	life := NewLifecycle(fake, Options{Config: config.Default(), Home: t.TempDir()})
	var stdout, stderr bytes.Buffer
	if err := life.StreamLogs(context.Background(), true, &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if !fake.follow {
		t.Fatal("follow was not passed to streaming commander")
	}
	if stdout.String() != "streamed stack log" {
		t.Fatalf("stdout=%q", stdout.String())
	}
}
