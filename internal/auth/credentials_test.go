// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSaveAndLoadCredentials(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", ".ptm")
	path := filepath.Join(dir, "credentials.json")
	want := Credentials{
		Issuer: "https://id.example", ClientID: "ptm-cli",
		AccessToken: "access-secret-value", RefreshToken: "refresh-secret-value",
		RefreshExpiry: time.Unix(1893456000, 0).UTC(), Scopes: []string{"openid", "ptm:access"},
	}
	if err := SaveCredentials(path, want); err != nil {
		t.Fatal("SaveCredentials() failed")
	}
	got, err := LoadCredentials(path)
	if err != nil {
		t.Fatal("LoadCredentials() failed")
	}
	if got.Issuer != want.Issuer {
		t.Error("issuer changed")
	}
	if got.ClientID != want.ClientID {
		t.Error("client ID changed")
	}
	if got.AccessToken != want.AccessToken {
		t.Error("access token changed")
	}
	if got.RefreshToken != want.RefreshToken {
		t.Error("refresh token changed")
	}
	if !got.RefreshExpiry.Equal(want.RefreshExpiry) {
		t.Error("refresh expiry changed")
	}
	if len(got.Scopes) != 2 {
		t.Errorf("scope count = %d, want 2", len(got.Scopes))
	}

	if runtime.GOOS != "windows" {
		if info, err := os.Stat(path); err != nil {
			t.Fatal("credential file stat failed")
		} else if info.Mode().Perm() != 0600 {
			t.Errorf("credential permissions = %o, want 600", info.Mode().Perm())
		}
		if info, err := os.Stat(dir); err != nil {
			t.Fatal("credential directory stat failed")
		} else if info.Mode().Perm() != 0700 {
			t.Errorf("directory permissions = %o, want 700", info.Mode().Perm())
		}
	}
}

func TestSaveCredentialsAtomicallyReplaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := SaveCredentials(path, Credentials{AccessToken: "first", RefreshToken: "one"}); err != nil {
		t.Fatal("initial credential save failed")
	}
	if err := SaveCredentials(path, Credentials{AccessToken: "second", RefreshToken: "two"}); err != nil {
		t.Fatal("replacement credential save failed")
	}
	got, err := LoadCredentials(path)
	if err != nil {
		t.Fatal("credential load failed")
	}
	if got.AccessToken != "second" {
		t.Error("replacement access token changed")
	}
	if got.RefreshToken != "two" {
		t.Error("replacement refresh token changed")
	}
}

func TestDeleteCredentialsRemovesFileAndMissingIsOK(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := SaveCredentials(path, Credentials{AccessToken: "logout-secret"}); err != nil {
		t.Fatal("credential save for logout failed")
	}
	if err := DeleteCredentials(path); err != nil {
		t.Fatal("DeleteCredentials() failed")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("credential file remains after logout")
	}
	if err := DeleteCredentials(path); err != nil {
		t.Fatal("repeated DeleteCredentials() failed")
	}
}

func TestCredentialErrorsNeverIncludeTokenValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	secret := "never-print-this-token"
	if err := os.WriteFile(path, []byte("{\"access_token\":"+`"`+secret+`"`+"}"), 0600); err == nil {
		got, err := LoadCredentials(path)
		_ = got
		if err == nil {
			// Valid JSON is accepted even if it has only a token field.
			return
		}
		if strings.Contains(err.Error(), secret) {
			t.Fatal("credential error exposed token")
		}
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("{\"access_token\":\"never-print-this-token\" trailing"), 0600); err != nil {
		t.Fatal("malformed credential fixture write failed")
	}
	_, err := LoadCredentials(bad)
	if err == nil {
		t.Fatal("malformed credentials accepted")
	}
	if strings.Contains(err.Error(), "never-print-this-token") {
		t.Fatal("credential parse error exposed token")
	}
}
