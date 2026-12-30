// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package timeperiod

import (
	"fmt"
	"strconv"
	"time"
)

func parseNegativeInteger(value string) (int, error) {
	if len(value) < 2 || value[0] != '-' {
		return 0, fmt.Errorf("invalid relative value %q: expected a strictly negative integer", value)
	}
	n, err := strconv.Atoi(value)
	if err != nil || n >= 0 {
		return 0, fmt.Errorf("invalid relative value %q: expected a strictly negative integer", value)
	}
	return n, nil
}

func parseDate(value string, location *time.Location) (time.Time, error) {
	if len(value) != len("2006-01-02") {
		return time.Time{}, fmt.Errorf("invalid date %q: expected YYYY-MM-DD", value)
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, location)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: expected a valid YYYY-MM-DD date", value)
	}
	return midnight(parsed), nil
}

func parseMonth(value string, location *time.Location) (time.Time, error) {
	if len(value) != len("2006-01") {
		return time.Time{}, fmt.Errorf("invalid month %q: expected YYYY-MM", value)
	}
	parsed, err := time.ParseInLocation("2006-01", value, location)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid month %q: expected a valid YYYY-MM month", value)
	}
	return midnight(parsed), nil
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}
