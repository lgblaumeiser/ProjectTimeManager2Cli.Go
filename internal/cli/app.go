// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

type App struct {
	version string
}

func NewApp(version string) *App {
	return &App{version: version}
}

var dateOptions = map[string]bool{
	"--day": true, "-d": true,
	"--month": true, "-m": true,
	"--period-start": true, "-s": true,
	"--period-end": true, "-e": true,
	"--week": true, "-w": true,
}

func (a *App) Run(args []string, stdout, stderr io.Writer) int {
	format := "table"
	filtered := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--format":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --format requires table or json")
				return ExitUsage
			}
			format = args[i+1]
			if format != "table" && format != "json" {
				fmt.Fprintf(stderr, "error: unsupported format %q (use table or json)\n", format)
				return ExitUsage
			}
			i++
		case strings.HasPrefix(arg, "--format="):
			format = strings.TrimPrefix(arg, "--format=")
			if format != "table" && format != "json" {
				fmt.Fprintf(stderr, "error: unsupported format %q (use table or json)\n", format)
				return ExitUsage
			}
		default:
			filtered = append(filtered, arg)
		}
	}

	if len(filtered) == 0 {
		writeGlobalHelp(stdout, a.version)
		return ExitSuccess
	}

	if filtered[0] == "-h" || filtered[0] == "--help" {
		writeGlobalHelp(stdout, a.version)
		return ExitSuccess
	}

	if filtered[0] == "lb" {
		if len(filtered) == 1 {
			return 0
		}
		for i := 1; i < len(filtered); i++ {
			arg := filtered[i]
			if arg == "-h" || arg == "--help" {
				writeLBHelp(stdout)
				return ExitSuccess
			}
			if equalsDateOption(arg) {
				fmt.Fprintf(stderr, "error: date options require separate option and value syntax (for example --day -1)\n")
				return ExitUsage
			}
			if dateOptions[arg] {
				if i+1 >= len(filtered) {
					fmt.Fprintf(stderr, "error: %s requires a value\n", arg)
					return ExitUsage
				}
				value := filtered[i+1]
				if !validDateOptionValue(arg, value) {
					fmt.Fprintf(stderr, "error: invalid value %q for %s\n", value, arg)
					return ExitUsage
				}
				i++
				continue
			}
			fmt.Fprintf(stderr, "error: unknown option %q for lb\n", arg)
			return ExitUsage
		}
		return ExitSuccess
	}

	fmt.Fprintf(stderr, "error: unknown command %q\n", filtered[0])
	fmt.Fprintln(stderr, "Run 'ptm --help' for usage.")
	_ = format
	return ExitUsage
}

func equalsDateOption(arg string) bool {
	option, _, found := strings.Cut(arg, "=")
	return found && dateOptions[option]
}

func validDateOptionValue(option, value string) bool {
	if strings.HasPrefix(value, "-") {
		n, err := strconv.Atoi(value)
		return err == nil && n < 0
	}
	if option == "--month" || option == "-m" {
		if _, err := time.Parse("2006-01", value); err == nil {
			return true
		}
		return false
	}
	if _, err := time.Parse("2006-01-02", value); err == nil {
		return true
	}
	return false
}

func writeGlobalHelp(w io.Writer, version string) {
	fmt.Fprintf(w, "ptm %s\n\n", version)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ptm [--format table|json] <command> [options]")
	fmt.Fprintln(w, "  ptm -h | --help")
	fmt.Fprintln(w, "\nCommands:")
	fmt.Fprintln(w, "  lb                list bookings")
	fmt.Fprintln(w, "\nGlobal options:")
	fmt.Fprintln(w, "  -h, --help        show help")
	fmt.Fprintln(w, "  --format table|json  select output format")
}

func writeLBHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ptm lb [--day YYYY-MM-DD | --day -1]")
	fmt.Fprintln(w, "\nOptions:")
	fmt.Fprintln(w, "  -d, --day VALUE   select a day")
	fmt.Fprintln(w, "  -h, --help        show help")
}
