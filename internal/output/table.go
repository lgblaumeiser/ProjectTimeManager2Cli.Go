// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package output

import (
	"fmt"
	"io"
	"strings"
)

// Table renders a readable two-dimensional text table.
func Table(w io.Writer, headers []string, rows [][]string) error {
	widths := make([]int, len(headers))
	for i, header := range headers {
		widths[i] = len(header)
	}
	for _, row := range rows {
		for i := range widths {
			if i < len(row) && len(row[i]) > widths[i] {
				widths[i] = len(row[i])
			}
		}
	}
	if _, err := fmt.Fprintln(w, strings.Join(paddedRow(headers, widths), "  ")); err != nil {
		return err
	}
	separators := make([]string, len(headers))
	for i, width := range widths {
		separators[i] = strings.Repeat("-", width)
	}
	if _, err := fmt.Fprintln(w, strings.Join(paddedRow(separators, widths), "  ")); err != nil {
		return err
	}
	for _, row := range rows {
		if _, err := fmt.Fprintln(w, strings.Join(paddedRow(row, widths), "  ")); err != nil {
			return err
		}
	}
	return nil
}

func paddedRow(row []string, widths []int) []string {
	result := make([]string, len(widths))
	for i, width := range widths {
		value := ""
		if i < len(row) {
			value = row[i]
		}
		result[i] = value + strings.Repeat(" ", width-len(value))
	}
	return result
}

func RenderTable(w io.Writer, headers []string, rows [][]string) error {
	return Table(w, headers, rows)
}
