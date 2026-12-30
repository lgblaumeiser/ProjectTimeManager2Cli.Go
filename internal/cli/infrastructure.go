// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/output"
)

func runInfrastructureCommand(args []string, format string, stdout, stderr io.Writer, client *api.Client) int {
	if len(args) == 0 {
		return ExitUsage
	}

	switch args[0] {
	case "backup":
		return runBackupCommand(args[1:], format, stdout, stderr, client)
	case "restore":
		return runRestoreCommand(args[1:], format, stdout, stderr, client)
	case "licenses":
		return runLicensesCommand(args[1:], format, stdout, stderr, client)
	}
	return ExitUsage
}

func runBackupCommand(args []string, format string, stdout, stderr io.Writer, client *api.Client) int {
	outputPath := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			writeBackupHelp(stdout)
			return ExitSuccess
		case arg == "-o" || arg == "--output":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: -o/--output requires a filename")
				return ExitUsage
			}
			outputPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--output="):
			outputPath = strings.TrimPrefix(arg, "--output=")
		default:
			fmt.Fprintf(stderr, "error: unknown option %q for backup\n", arg)
			return ExitUsage
		}
	}
	if outputPath == "" {
		fmt.Fprintln(stderr, "error: backup requires -o/--output <filename>")
		return ExitUsage
	}

	payload, err := client.Backup(context.Background())
	if err != nil {
		return writeAPIError(stderr, err)
	}
	if err := api.ValidateBackupZIP(payload); err != nil {
		fmt.Fprintf(stderr, "error: invalid backup payload: %v\n", err)
		return ExitOperational
	}
	if err := os.WriteFile(outputPath, payload, 0600); err != nil {
		fmt.Fprintln(stderr, "error: unable to write backup output")
		return ExitOperational
	}
	if format == "json" {
		if err := output.JSON(stdout, nil); err != nil {
			fmt.Fprintln(stderr, "error: unable to write JSON output")
			return ExitOperational
		}
		return ExitSuccess
	}
	fmt.Fprintf(stdout, "backup written to %s\n", outputPath)
	return ExitSuccess
}

func runRestoreCommand(args []string, format string, stdout, stderr io.Writer, client *api.Client) int {
	archivePath := ""
	force := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			writeRestoreHelp(stdout)
			return ExitSuccess
		case arg == "--force" || arg == "-f":
			force = true
		case strings.HasPrefix(arg, "-"):
			fmt.Fprintf(stderr, "error: unknown option %q for restore\n", arg)
			return ExitUsage
		default:
			if archivePath != "" {
				fmt.Fprintln(stderr, "error: restore accepts exactly one archive file")
				return ExitUsage
			}
			archivePath = arg
		}
	}
	if archivePath == "" {
		fmt.Fprintln(stderr, "error: restore requires a backup archive")
		return ExitUsage
	}

	payload, err := os.ReadFile(archivePath)
	if err != nil {
		fmt.Fprintln(stderr, "error: unable to read restore archive")
		return ExitOperational
	}

	// Restore performs archive validation before the API mutation. This also
	// prevents API input with invalid ZIP/JSON fields from reaching the server.
	if err := api.ValidateRestoreArchive(payload); err != nil {
		fmt.Fprintf(stderr, "error: invalid restore archive: %v\n", err)
		return ExitOperational
	}

	if !force {
		fmt.Fprint(stderr, "Restore will replace existing activities and bookings. Continue? [y/N]: ")
		var answer string
		if _, err := fmt.Fscan(os.Stdin, &answer); err != nil {
			return ExitUsage
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer != "y" && answer != "yes" {
			fmt.Fprintln(stderr, "restore cancelled")
			return ExitUsage
		}
	}

	if err := client.Restore(context.Background(), payload); err != nil {
		return writeAPIError(stderr, err)
	}
	if format == "json" {
		if err := output.JSON(stdout, nil); err != nil {
			fmt.Fprintln(stderr, "error: unable to write JSON output")
			return ExitOperational
		}
		return ExitSuccess
	}
	fmt.Fprintln(stdout, "restored")
	return ExitSuccess
}

func runLicensesCommand(args []string, format string, stdout, stderr io.Writer, client *api.Client) int {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			writeLicensesHelp(stdout)
			return ExitSuccess
		}
		fmt.Fprintf(stderr, "error: unknown option %q for licenses\n", arg)
		return ExitUsage
	}
	text, err := client.License(context.Background())
	if err != nil {
		return writeAPIError(stderr, err)
	}
	if format == "json" {
		if err := output.JSON(stdout, text); err != nil {
			fmt.Fprintln(stderr, "error: unable to write JSON output")
			return ExitOperational
		}
		return ExitSuccess
	}
	fmt.Fprint(stdout, text)
	return ExitSuccess
}

func writeBackupHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ptm backup -o|--output <filename>")
}

func writeRestoreHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ptm restore <archive.zip> [--force]")
}

func writeLicensesHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ptm licenses")
}
