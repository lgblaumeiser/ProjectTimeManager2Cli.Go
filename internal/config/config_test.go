// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("PTM_API_URL", "")
	t.Setenv("PTM_ISSUER", "")
	t.Setenv("PTM_CLIENT_ID", "")
	t.Setenv("PTM_FORMAT", "")

	got, err := Load(filepath.Join(t.TempDir(), "missing.yaml"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.APIURL != "http://localhost:8080" {
		t.Errorf("APIURL = %q", got.APIURL)
	}
	if got.Issuer != "http://localhost:1411" {
		t.Errorf("Issuer = %q", got.Issuer)
	}
	if got.ClientID != "ptm-cli" {
		t.Errorf("ClientID = %q", got.ClientID)
	}
	if got.Format != "table" {
		t.Errorf("Format = %q", got.Format)
	}
}

func TestLoadPrecedenceEnvironmentOverFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := []byte("api_url: https://file.example\nissuer: https://file-id.example\nclient_id: file-client\nformat: json\n")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PTM_API_URL", "https://env.example")
	t.Setenv("PTM_ISSUER", "https://env-id.example")
	t.Setenv("PTM_CLIENT_ID", "env-client")
	t.Setenv("PTM_FORMAT", "table")

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.APIURL != "https://env.example" || got.Issuer != "https://env-id.example" || got.ClientID != "env-client" || got.Format != "table" {
		t.Error("environment precedence did not produce the expected configuration")
	}
}

func TestLoadFileWithoutEnvironment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := []byte("api_url: https://file.example\nissuer: https://file-id.example\nclient_id: file-client\nformat: json\n")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"PTM_API_URL", "PTM_ISSUER", "PTM_CLIENT_ID", "PTM_FORMAT"} {
		t.Setenv(key, "")
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.APIURL != "https://file.example" || got.Issuer != "https://file-id.example" || got.ClientID != "file-client" || got.Format != "json" {
		t.Error("file configuration did not produce the expected values")
	}
}

func TestLoadInvalidFormat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("format: xml\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load() accepted unsupported format")
	}
}

func TestOverrideExplicitValuesWinAndInvalidFormatRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := []byte("api_url: https://file.example\nissuer: https://file-id.example\nclient_id: file-client\nformat: table\nproject_name: file-project\n")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PTM_API_URL", "https://env.example")
	t.Setenv("PTM_ISSUER", "https://env-id.example")
	t.Setenv("PTM_CLIENT_ID", "env-client")
	t.Setenv("PTM_FORMAT", "table")
	t.Setenv("PTM_PROJECT", "env-project")

	base, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	overrides := Config{
		APIURL:      "https://flag.example",
		Issuer:      "https://flag-id.example",
		ClientID:    "flag-client",
		Format:      "json",
		ProjectName: "flag-project",
	}
	got, err := base.Override(overrides)
	if err != nil {
		t.Fatalf("Override() error = %v", err)
	}
	if got.APIURL != overrides.APIURL || got.Issuer != overrides.Issuer || got.ClientID != overrides.ClientID || got.Format != overrides.Format || got.ProjectName != overrides.ProjectName {
		t.Fatal("explicit override values did not win")
	}

	if _, err := base.Override(Config{Format: "xml"}); err == nil {
		t.Fatal("Override() accepted unsupported format")
	}
}

func TestOverrideRejectsInvalidRequiredValues(t *testing.T) {
	base := Default()
	for _, test := range []struct {
		name     string
		override Config
	}{
		{name: "empty API URL", override: Config{APIURL: "   "}},
		{name: "invalid API URL", override: Config{APIURL: "not-a-url"}},
		{name: "empty issuer", override: Config{Issuer: "\t"}},
		{name: "invalid issuer", override: Config{Issuer: "://bad"}},
		{name: "empty client ID", override: Config{ClientID: " "}},
		{name: "empty project name", override: Config{ProjectName: " "}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := base.Override(test.override); err == nil {
				t.Fatal("Override() accepted invalid required value")
			}
		})
	}
}

func TestLoadRedirectURIAndCallbackPortConsistency(t *testing.T) {
	for _, test := range []struct {
		name    string
		content string
	}{
		{name: "non loopback host", content: "redirect_uri: http://example.com:37623/callback\ncallback_port: 37623\n"},
		{name: "port mismatch", content: "redirect_uri: http://127.0.0.1:37624/callback\ncallback_port: 37623\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.yaml")
			if err := os.WriteFile(path, []byte(test.content), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Fatal("Load() accepted inconsistent callback configuration")
			}
		})
	}
}

func TestLoadBlankRedirectUsesFixedCallbackPort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("redirect_uri: \"\"\ncallback_port: 37623\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.RedirectURI != "http://127.0.0.1:37623/callback" {
		t.Fatalf("RedirectURI = %q", got.RedirectURI)
	}
}
