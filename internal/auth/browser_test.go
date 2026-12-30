// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package auth

import (
	"testing"
)

func TestOpenBrowserRejectsEmptyURL(t *testing.T) {
	if err := OpenBrowser(""); err == nil {
		t.Fatal("OpenBrowser accepted an empty URL")
	}
}
