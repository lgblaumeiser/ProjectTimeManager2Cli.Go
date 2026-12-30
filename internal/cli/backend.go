// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
	appdocker "github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/docker"
)

func (a *App) SetBackendCommander(commander appdocker.Commander) {
	a.backendCommander = commander
}

func runBackendCommand(args []string, configPath, apiURL string, commander appdocker.Commander, readyProbe func(context.Context, string) error, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		fmt.Fprintln(stderr, "usage: ptm backend <start|stop|status|logs> [options]")
		return ExitUsage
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
