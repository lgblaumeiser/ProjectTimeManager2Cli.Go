// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package main

import (
	"io"
	"os"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/cli"
)

var version = "dev"

func run(version string, args []string, stdout, stderr io.Writer) int {
	app := cli.NewApp(version)
	return app.Run(args, stdout, stderr)
}

func main() {
	os.Exit(run(version, os.Args[1:], os.Stdout, os.Stderr))
}
