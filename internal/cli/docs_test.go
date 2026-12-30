// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocumentationCoversLegacyCommandsAndOperations(t *testing.T) {
	docFiles := []string{
		filepath.Join("..", "..", "README.md"),
		filepath.Join("..", "..", "docs", "CLI.md"),
		filepath.Join("..", "..", "docs", "Authentication.md"),
		filepath.Join("..", "..", "docs", "Docker.md"),
		filepath.Join("..", "..", "docs", "Release.md"),
	}

	var combined strings.Builder
	for _, path := range docFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("unable to read %s: %v", path, err)
		}
		combined.Write(data)
		combined.WriteByte('\n')
	}

	docs := combined.String()
	required := []string{
		"aa", "add_activity", "ca", "change_activity", "da", "delete_activity", "la", "list_activities",
		"ab", "add_booking", "db", "delete_booking", "cb", "change_booking", "br", "add_break", "lb", "list_bookings",
		"ha", "hour_analysis", "ac", "activities_analysis", "pa", "projects_analysis",
		"backup", "restore", "licenses", "login", "logout", "login status",
		"backend start", "backend stop", "backend status", "backend logs",
		"backend configure",
		"--api-url", "--config", "--format", "-h", "--help",
		"--day -1", "--month -1", "--period-start -30", "--period-end -1",
		"~/.ptm", "Pocket ID", "--force", "GitHub Actions", "GitHub Release",
	}
	for _, text := range required {
		if !strings.Contains(docs, text) {
			t.Errorf("documentation does not contain %q", text)
		}
	}

	for _, forbidden := range []string{"get_activity", "get_booking"} {
		if strings.Contains(docs, forbidden) {
			t.Errorf("documentation unexpectedly contains unsupported command %q", forbidden)
		}
	}
}
