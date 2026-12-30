// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

type Verifier string
type Challenge string

type PKCE struct {
	Verifier  Verifier
	Challenge Challenge
}

func NewPKCE() (Verifier, Challenge, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}
	verifier := Verifier(base64.RawURLEncoding.EncodeToString(bytes))
	sum := sha256.Sum256([]byte(verifier))
	challenge := Challenge(base64.RawURLEncoding.EncodeToString(sum[:]))
	return verifier, challenge, nil
}
