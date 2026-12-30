// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
	appdocker "github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/docker"
)

var projectNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

func (a *App) SetBackendCommander(commander appdocker.Commander) {
	a.backendCommander = commander
}

func runBackendCommand(args []string, configPath, apiURL string, stdin io.Reader, commander appdocker.Commander, readyProbe func(context.Context, string) error, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "usage: ptm backend <configure|start|stop|status|logs> [options]")
		return ExitUsage
	}

	if args[1] == "configure" {
		return runBackendConfigure(args[2:], configPath, stdin, stdout, stderr)
	}

	composeFile := ""
	image := ""
	follow := false
	for i := 2; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "-f", "--follow":
			follow = true
		case "--compose-file":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --compose-file requires a path")
				return ExitUsage
			}
			composeFile = args[i+1]
			i++
		case "--image":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --image requires an image name")
				return ExitUsage
			}
			image = args[i+1]
			i++
		default:
			if strings.HasPrefix(arg, "-") {
				fmt.Fprintf(stderr, "error: unknown backend option %q\n", arg)
				return ExitUsage
			}
			fmt.Fprintf(stderr, "error: backend %s accepts no positional arguments\n", args[1])
			return ExitUsage
		}
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		fmt.Fprintln(stderr, "error: unable to load backend configuration")
		return ExitOperational
	}
	if apiURL != "" {
		cfg, err = cfg.Override(config.Config{APIURL: apiURL})
		if err != nil {
			fmt.Fprintln(stderr, "error: unable to load backend configuration")
			return ExitOperational
		}
	}
	if composeFile != "" {
		cfg, err = cfg.Override(config.Config{ComposeFile: composeFile})
		if err != nil {
			fmt.Fprintln(stderr, "error: invalid compose file")
			return ExitBackend
		}
	}
	if image != "" {
		cfg, err = cfg.Override(config.Config{BackendImage: image})
		if err != nil {
			fmt.Fprintln(stderr, "error: invalid backend image")
			return ExitBackend
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	ptmHome := filepath.Join(home, ".ptm")
	life := appdocker.NewLifecycle(commander, appdocker.Options{Config: cfg, Home: ptmHome, Timeout: 30 * time.Second, PollInterval: 500 * time.Millisecond, ReadyProbe: readyProbe})

	switch args[1] {
	case "start":
		if err := life.Start(context.Background()); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitBackend
		}
		fmt.Fprintln(stdout, "backend started")
		return ExitSuccess
	case "stop":
		if err := life.Stop(context.Background()); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitBackend
		}
		fmt.Fprintln(stdout, "backend stopped")
		return ExitSuccess
	case "status":
		status, err := life.Status(context.Background())
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitBackend
		}
		fmt.Fprint(stdout, status)
		if status != "" && !strings.HasSuffix(status, "\n") {
			fmt.Fprintln(stdout)
		}
		return ExitSuccess
	case "logs":
		if err := life.StreamLogs(context.Background(), follow, stdout, stderr); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitBackend
		}
		return ExitSuccess
	default:
		fmt.Fprintf(stderr, "error: unknown backend subcommand %q\n", args[1])
		return ExitUsage
	}
}

func runBackendConfigure(args []string, configPath string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "error: backend configure accepts no arguments")
		return ExitUsage
	}

	targetPath, err := resolveConfigDestination(configPath)
	if err != nil {
		fmt.Fprintln(stderr, "error: unable to resolve configuration path")
		return ExitOperational
	}

	if _, err := os.Stat(targetPath); err == nil {
		fmt.Fprintln(stderr, "error: configuration destination already exists")
		return ExitOperational
	} else if !os.IsNotExist(err) {
		fmt.Fprintln(stderr, "error: unable to inspect configuration path")
		return ExitOperational
	}

	if stdin == nil {
		stdin = os.Stdin
	}

	reader := bufio.NewReader(stdin)
	image, err := promptLine(reader, stdout, "Backend image: ")
	if err != nil {
		if errors.Is(err, io.EOF) {
			fmt.Fprintln(stderr, "error: backend image is required")
			return ExitUsage
		}
		fmt.Fprintln(stderr, "error: unable to read backend image")
		return ExitOperational
	}
	if !isSafeBackendImage(image) {
		fmt.Fprintln(stderr, "error: backend image must be printable ASCII and must not contain quotes or backslashes")
		return ExitUsage
	}

	projectName, err := promptLine(reader, stdout, "Project name [ptm]: ")
	if err != nil {
		if !errors.Is(err, io.EOF) {
			fmt.Fprintln(stderr, "error: unable to read project name")
			return ExitOperational
		}
		projectName = ""
	}
	if strings.TrimSpace(projectName) == "" {
		projectName = "ptm"
	}
	if !projectNamePattern.MatchString(projectName) {
		fmt.Fprintln(stderr, "error: project name must match [a-z0-9][a-z0-9_-]*")
		return ExitUsage
	}

	parentDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(parentDir, 0700); err != nil {
		fmt.Fprintln(stderr, "error: unable to create configuration directory")
		return ExitOperational
	}

	file, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		fmt.Fprintln(stderr, "error: unable to create configuration file")
		return ExitOperational
	}
	keepFile := false
	defer func() {
		_ = file.Close()
		if !keepFile {
			_ = os.Remove(targetPath)
		}
	}()

	content := fmt.Sprintf("backend_image: %s\nproject_name: %s\n", yamlQuotedScalar(image), yamlQuotedScalar(projectName))
	if _, err := io.WriteString(file, content); err != nil {
		fmt.Fprintln(stderr, "error: unable to write configuration file")
		return ExitOperational
	}
	if err := file.Chmod(0600); err != nil {
		fmt.Fprintln(stderr, "error: unable to set configuration file permissions")
		return ExitOperational
	}
	if err := file.Close(); err != nil {
		fmt.Fprintln(stderr, "error: unable to finalize configuration file")
		return ExitOperational
	}

	keepFile = true
	fmt.Fprintf(stdout, "wrote backend configuration to %s\n", targetPath)
	return ExitSuccess
}

func promptLine(reader *bufio.Reader, stdout io.Writer, prompt string) (string, error) {
	fmt.Fprint(stdout, prompt)
	line, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	line = strings.TrimSpace(line)
	if errors.Is(err, io.EOF) && line == "" {
		return "", io.EOF
	}
	return line, nil
}

func isSafeBackendImage(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '!' || r > '~' {
			return false
		}
		if r == '"' || r == '\'' || r == '\\' {
			return false
		}
	}
	return true
}

func resolveConfigDestination(configPath string) (string, error) {
	if configPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, ".ptm", "config.yaml"), nil
	}
	if strings.HasPrefix(configPath, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return filepath.Join(home, strings.TrimPrefix(configPath, "~/")), nil
		}
	}
	return configPath, nil
}

func yamlQuotedScalar(value string) string {
	return fmt.Sprintf("\"%s\"", value)
}
