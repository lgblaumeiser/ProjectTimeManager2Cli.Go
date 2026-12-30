// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package output

import (
	"encoding/json"
	"io"
)

// JSON encodes exactly one JSON value to stdout; no human status prefix is added.
func JSON(w io.Writer, value any) error {
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func RenderJSON(w io.Writer, value any) error { return JSON(w, value) }
