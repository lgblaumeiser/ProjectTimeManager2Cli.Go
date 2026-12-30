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
		t.Errorf("unexpected precedence result: %+v", got)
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
		t.Errorf("unexpected file result: %+v", got)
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
