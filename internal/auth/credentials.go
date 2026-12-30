// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// Credentials contains the locally stored OIDC session used by API requests.
type Credentials struct {
	Issuer           string    `json:"issuer,omitempty"`
	ClientID         string    `json:"client_id,omitempty"`
	AccessToken      string    `json:"access_token,omitempty"`
	RefreshToken     string    `json:"refresh_token,omitempty"`
	AccessExpiry     time.Time `json:"access_expiry,omitempty"`
	AccessExpiresAt  time.Time `json:"access_expires_at,omitempty"`
	RefreshExpiry    time.Time `json:"refresh_expiry,omitempty"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at,omitempty"`
	Scopes           []string  `json:"scopes,omitempty"`
}

// SaveCredentials stores credentials atomically with restrictive Unix permissions.
func SaveCredentials(path string, credentials Credentials) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("unable to create credentials directory")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(dir, 0700); err != nil {
			return fmt.Errorf("unable to secure credentials directory")
		}
	}

	payload, err := json.Marshal(credentials)
	if err != nil {
		return fmt.Errorf("unable to encode credentials")
	}

	tmp, err := os.CreateTemp(dir, ".credentials-*")
	if err != nil {
		return fmt.Errorf("unable to create temporary credentials file")
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if runtime.GOOS != "windows" {
		if err := tmp.Chmod(0600); err != nil {
			tmp.Close()
			return fmt.Errorf("unable to secure credentials file")
		}
	}
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return fmt.Errorf("unable to write credentials")
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("unable to sync credentials")
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("unable to close credentials")
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("unable to replace credentials")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0600); err != nil {
			return fmt.Errorf("unable to secure credentials file")
		}
	}
	return nil
}

// LoadCredentials reads the local JSON credentials document.
func LoadCredentials(path string) (Credentials, error) {
	payload, err := os.ReadFile(path)
	if err != nil {
		return Credentials{}, err
	}
	var credentials Credentials
	if err := json.Unmarshal(payload, &credentials); err != nil {
		return Credentials{}, fmt.Errorf("invalid credentials file")
	}
	if credentials.AccessExpiry.IsZero() && !credentials.AccessExpiresAt.IsZero() {
		credentials.AccessExpiry = credentials.AccessExpiresAt
	}
	if credentials.RefreshExpiry.IsZero() && !credentials.RefreshExpiresAt.IsZero() {
		credentials.RefreshExpiry = credentials.RefreshExpiresAt
	}
	return credentials, nil
}

// DeleteCredentials removes the local credentials document. A missing file is already logged out.
func DeleteCredentials(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("unable to delete credentials")
	}
	return nil
}
