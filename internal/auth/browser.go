// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"fmt"
	"net/url"
	"os/exec"
	"runtime"
)

var BrowserOpener = OpenBrowser

func OpenBrowser(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
		return fmt.Errorf("invalid authorization URL")
	}

	var command string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		command, args = "open", []string{rawURL}
	case "windows":
		command, args = "rundll32", []string{"url.dll,FileProtocolHandler", rawURL}
	default:
		command, args = "xdg-open", []string{rawURL}
	}
	if err := exec.Command(command, args...).Start(); err != nil {
		return fmt.Errorf("unable to open browser")
	}
	return nil
}
