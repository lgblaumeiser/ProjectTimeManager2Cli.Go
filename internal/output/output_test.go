// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package output

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestTableAndJSON(t *testing.T) {
	var table bytes.Buffer
	if err := Table(&table, []string{"ID", "Name"}, [][]string{{"1", "One"}}); err != nil {
		t.Fatal(err)
	}
	if table.Len() == 0 {
		t.Fatal("table output is empty")
	}

	var js bytes.Buffer
	if err := JSON(&js, map[string]any{"success": true}); err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(js.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if decoded["success"] != true {
		t.Fatalf("unexpected JSON: %s", js.String())
	}
}
