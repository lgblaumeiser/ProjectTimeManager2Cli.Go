package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/legacybackup"
)

const usage = `Usage: ptm-convert input.zip output.zip

Convert a single-user legacy backup offline. The output must not already exist.
Warning: ptm restore replaces the signed-in user's existing activities and bookings.
`

type conversionHooks struct {
	afterTemp     func(string)
	beforePublish func(string)
	write         func(*os.File, []byte) (int, error)
	cleanup       func(func() error) error
}

func run(args []string, stdout, stderr io.Writer) int {
	return runWithHooks(args, stdout, stderr, conversionHooks{})
}

func runWithHooks(args []string, stdout, stderr io.Writer, hooks conversionHooks) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		if _, err := fmt.Fprint(stdout, usage); err != nil {
			fmt.Fprintf(stderr, "write stdout: %v\n", err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	} else if len(args) > 0 && strings.HasPrefix(args[0], "-") {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if len(args) != 2 || args[0] == "" || args[1] == "" {
		fmt.Fprint(stderr, usage)
		return 2
	}

	input, err := os.Open(args[0])
	if err != nil {
		fmt.Fprintf(stderr, "open input: %v\n", err)
		return 1
	}
	data, readErr := io.ReadAll(io.LimitReader(input, api.MaxRestoreBytes+1))
	closeErr := input.Close()
	if readErr != nil {
		fmt.Fprintf(stderr, "read input: %v\n", readErr)
		return 1
	}
	if closeErr != nil {
		fmt.Fprintf(stderr, "close input: %v\n", closeErr)
		return 1
	}
	if int64(len(data)) > api.MaxRestoreBytes {
		fmt.Fprintln(stderr, "input archive exceeds size limit")
		return 1
	}
	result, err := legacybackup.Convert(data)
	if err != nil {
		fmt.Fprintf(stderr, "convert: %v\n", err)
		return 1
	}

	published, err := publishArchive(args[1], result.Archive, hooks)
	if err != nil {
		if published {
			fmt.Fprintf(stderr, "output published in the original directory for %s, but operation failed: %v\n", args[1], err)
		} else {
			fmt.Fprintf(stderr, "output not published: %v\n", err)
		}
		return 1
	}
	if _, err := fmt.Fprintf(stdout, "Converted %d activities and %d bookings to %s\n", result.Activities, result.Bookings, args[1]); err != nil {
		fmt.Fprintf(stderr, "output published in the original directory for %s, but writing stdout failed: %v\n", args[1], err)
		return 1
	}
	return 0
}

func publishArchive(output string, archive []byte, hooks conversionHooks) (published bool, resultErr error) {
	stage, err := newOutputStage(output)
	if err != nil {
		return false, err
	}
	defer func() {
		cleanup := stage.cleanup
		if hooks.cleanup != nil {
			cleanup = func() error { return hooks.cleanup(stage.cleanup) }
		}
		if err := cleanup(); err != nil {
			resultErr = errors.Join(resultErr, fmt.Errorf("cleanup temporary output in %s: %w", filepath.Dir(stage.tempPath()), err))
		}
	}()
	if hooks.afterTemp != nil {
		hooks.afterTemp(stage.tempPath())
	}
	write := stage.file.Write
	if hooks.write != nil {
		write = func(data []byte) (int, error) { return hooks.write(stage.file, data) }
	}
	written, writeErr := write(archive)
	if writeErr == nil && written != len(archive) {
		writeErr = io.ErrShortWrite
	}
	closeErr := stage.file.Close()
	stage.file = nil
	if writeErr != nil || closeErr != nil {
		return false, errors.Join(wrapError("write output", writeErr), wrapError("close output", closeErr))
	}
	if hooks.beforePublish != nil {
		hooks.beforePublish(stage.tempPath())
	}
	published, err = stage.publish()
	if err != nil {
		return published, fmt.Errorf("publish output: %w", err)
	}
	return true, nil
}

func wrapError(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
