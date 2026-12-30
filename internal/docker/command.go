// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package docker

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

// Commander abstracts Docker/Compose operations for lifecycle tests and CLI use.
type Commander interface {
	ComposeUp(ctx context.Context, composeFile, projectName string, env []string) error
	ComposeStop(ctx context.Context, composeFile, projectName string, env []string) error
	Status(ctx context.Context, composeFile, projectName string, env []string) (string, error)
	Logs(ctx context.Context, composeFile, projectName string, env []string, follow bool) (string, error)
	Pull(ctx context.Context, image string) error
}

// StreamingCommander streams Docker process output instead of buffering it.
type StreamingCommander interface {
	StreamLogs(ctx context.Context, composeFile, projectName string, env []string, follow bool, stdout, stderr io.Writer) error
}

// CLICommander invokes Docker Compose directly.
type CLICommander struct{}

func NewCommand() *CLICommander { return &CLICommander{} }

func (c *CLICommander) available(ctx context.Context) error {
	if _, err := exec.LookPath("docker"); err != nil {
		return fmt.Errorf("Docker is not available")
	}
	cmd := exec.CommandContext(ctx, "docker", "compose", "version")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("Docker Compose is not available")
	} else if len(bytes.TrimSpace(out)) == 0 {
		return fmt.Errorf("Docker Compose is not available")
	}
	return nil
}

func composeArgs(projectName, composeFile string, action ...string) []string {
	args := []string{"compose", "--project-name", projectName, "-f", composeFile}
	return append(args, action...)
}

func (c *CLICommander) ComposeUp(ctx context.Context, composeFile, projectName string, env []string) error {
	if err := c.available(ctx); err != nil {
		return err
	}
	return runSafe(ctx, env, "docker", composeArgs(projectName, composeFile, "up", "-d", "--remove-orphans")...)
}

func (c *CLICommander) ComposeStop(ctx context.Context, composeFile, projectName string, env []string) error {
	if err := c.available(ctx); err != nil {
		return err
	}
	return runSafe(ctx, env, "docker", composeArgs(projectName, composeFile, "stop")...)
}

func (c *CLICommander) Status(ctx context.Context, composeFile, projectName string, env []string) (string, error) {
	if err := c.available(ctx); err != nil {
		return "", err
	}
	out, err := runOutput(ctx, env, "docker", composeArgs(projectName, composeFile, "ps")...)
	if err != nil {
		return "", fmt.Errorf("Docker status failed")
	}
	return out, nil
}

func (c *CLICommander) Logs(ctx context.Context, composeFile, projectName string, env []string, follow bool) (string, error) {
	if err := c.available(ctx); err != nil {
		return "", err
	}
	action := []string{"logs", "--tail", "200"}
	if follow {
		action = append(action, "-f")
	}
	out, err := runOutput(ctx, env, "docker", composeArgs(projectName, composeFile, action...)...)
	if err != nil {
		return "", fmt.Errorf("Docker logs failed")
	}
	return out, nil
}

func (c *CLICommander) StreamLogs(ctx context.Context, composeFile, projectName string, env []string, follow bool, stdout, stderr io.Writer) error {
	if err := c.available(ctx); err != nil {
		return err
	}
	action := []string{"logs", "--tail", "200"}
	if follow {
		action = append(action, "-f")
	}
	cmd := exec.CommandContext(ctx, "docker", composeArgs(projectName, composeFile, action...)...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Docker logs failed")
	}
	return nil
}

func (c *CLICommander) Pull(ctx context.Context, image string) error {
	if err := c.available(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(image) == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, "docker", "image", "inspect", image)
	if err := cmd.Run(); err == nil {
		return nil
	}
	return runSafe(ctx, nil, "docker", "pull", image)
}

func runSafe(ctx context.Context, env []string, name string, args ...string) error {
	_, err := runOutput(ctx, env, name, args...)
	return err
}

func runOutput(ctx context.Context, env []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var out bytes.Buffer
	cmd.Stdout = io.MultiWriter(&out, os.Stdout)
	cmd.Stderr = io.MultiWriter(&out, os.Stderr)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("Docker command failed")
	}
	return out.String(), nil
}
