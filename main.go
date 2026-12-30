// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package main

import (
	"os"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/cli"
)

func main() {
	app := cli.NewApp("dev")
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
