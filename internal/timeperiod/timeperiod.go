// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package timeperiod

import (
	"fmt"
	"time"
)

// MonthRange is an absolute month interval with an exclusive End.
type MonthRange struct {
	Start time.Time
	End   time.Time
}

// Range is an absolute time interval with an exclusive End.
type Range struct {
	Start time.Time
	End   time.Time
}

// ResolveDay resolves a strict negative-relative or absolute YYYY-MM-DD day.
func ResolveDay(value string, now time.Time) (time.Time, error) {
	if len(value) > 0 && value[0] == '-' {
		n, err := parseNegativeInteger(value)
		if err != nil {
			return time.Time{}, err
		}
		return midnight(now.AddDate(0, 0, n)), nil
	}
	return parseDate(value, now.Location())
}

// ResolveMonth resolves a strict negative-relative or absolute YYYY-MM month.
// The returned range is [Start, End), with End on the first day of the next month.
func ResolveMonth(value string, now time.Time) (MonthRange, error) {
	var start time.Time

	if len(value) > 0 && value[0] == '-' {
		n, err := parseNegativeInteger(value)
		if err != nil {
			return MonthRange{}, err
		}
		currentMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		selected := currentMonth.AddDate(0, n, 0)
		start = time.Date(selected.Year(), selected.Month(), 1, 0, 0, 0, 0, now.Location())
	} else {
		var err error
		start, err = parseMonth(value, now.Location())
		if err != nil {
			return MonthRange{}, err
		}
	}

	end := start.AddDate(0, 1, 0)
	return MonthRange{Start: start, End: end}, nil
}

// ResolvePeriod resolves two strict day values into an absolute [Start, End) range.
func ResolvePeriod(start, end string, now time.Time) (Range, error) {
	if start == "" {
		return Range{}, fmt.Errorf("period start is required")
	}
	if end == "" {
		return Range{}, fmt.Errorf("period end is required")
	}

	resolvedStart, err := ResolveDay(start, now)
	if err != nil {
		return Range{}, fmt.Errorf("invalid period start: %w", err)
	}
	resolvedEnd, err := ResolveDay(end, now)
	if err != nil {
		return Range{}, fmt.Errorf("invalid period end: %w", err)
	}
	if resolvedEnd.Before(resolvedStart) {
		return Range{}, fmt.Errorf("period end %q is before period start %q", end, start)
	}

	return Range{Start: resolvedStart, End: resolvedEnd}, nil
}
