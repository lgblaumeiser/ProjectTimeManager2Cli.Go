// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package timeperiod

import (
	"testing"
	"time"
)

func TestResolveDayRelative(t *testing.T) {
	now := time.Date(2026, time.December, 30, 15, 4, 5, 0, time.UTC)
	got, err := ResolveDay("-1", now)
	if err != nil {
		t.Fatalf("ResolveDay() error = %v", err)
	}
	want := time.Date(2026, time.December, 29, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("ResolveDay() = %v, want %v", got, want)
	}
}

func TestResolveDayAbsoluteAndLeapYear(t *testing.T) {
	now := time.Date(2026, time.December, 30, 15, 4, 5, 0, time.UTC)

	got, err := ResolveDay("2024-02-29", now)
	if err != nil {
		t.Fatalf("ResolveDay() error = %v", err)
	}
	want := time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("ResolveDay() = %v, want %v", got, want)
	}

	got, err = ResolveDay("-1", time.Date(2024, time.March, 1, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ResolveDay() leap year error = %v", err)
	}
	want = time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("ResolveDay() leap year = %v, want %v", got, want)
	}
}

func TestResolveDayYearBoundaryAndInvalidValues(t *testing.T) {
	now := time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)
	got, err := ResolveDay("-1", now)
	if err != nil {
		t.Fatalf("ResolveDay() error = %v", err)
	}
	want := time.Date(2025, time.December, 31, 0, 0, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("ResolveDay() year boundary = %v, want %v", got, want)
	}

	for _, value := range []string{"0", "1", "+1", "-0", "-1x", "2026-02-29", "2026-13-01"} {
		if _, err := ResolveDay(value, now); err == nil {
			t.Errorf("ResolveDay(%q) succeeded, want error", value)
		}
	}
}

func TestResolveMonthRelative(t *testing.T) {
	now := time.Date(2026, time.December, 30, 15, 4, 5, 0, time.UTC)
	got, err := ResolveMonth("-1", now)
	if err != nil {
		t.Fatalf("ResolveMonth() error = %v", err)
	}
	wantStart := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	if !got.Start.Equal(wantStart) || !got.End.Equal(wantEnd) {
		t.Fatalf("ResolveMonth() = [%v, %v), want [%v, %v)", got.Start, got.End, wantStart, wantEnd)
	}
}

func TestResolveMonthAbsoluteLeapAndYearBoundary(t *testing.T) {
	now := time.Date(2026, time.December, 30, 15, 4, 5, 0, time.UTC)
	got, err := ResolveMonth("2024-02", now)
	if err != nil {
		t.Fatalf("ResolveMonth() error = %v", err)
	}
	wantStart := time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC)
	if !got.Start.Equal(wantStart) || !got.End.Equal(wantEnd) {
		t.Fatalf("ResolveMonth() = [%v, %v), want [%v, %v)", got.Start, got.End, wantStart, wantEnd)
	}

	got, err = ResolveMonth("-1", time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("ResolveMonth() year boundary error = %v", err)
	}
	wantStart = time.Date(2025, time.December, 1, 0, 0, 0, 0, time.UTC)
	wantEnd = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	if !got.Start.Equal(wantStart) || !got.End.Equal(wantEnd) {
		t.Fatalf("ResolveMonth() year boundary = [%v, %v), want [%v, %v)", got.Start, got.End, wantStart, wantEnd)
	}
}

func TestResolveMonthRejectsInvalidValues(t *testing.T) {
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	for _, value := range []string{"0", "1", "+1", "-0", "-1x", "2026-13", "2026-2", "2026-02-01"} {
		if _, err := ResolveMonth(value, now); err == nil {
			t.Errorf("ResolveMonth(%q) succeeded, want error", value)
		}
	}
}

func TestResolvePeriodRelativeAndExclusiveEnd(t *testing.T) {
	now := time.Date(2026, time.December, 30, 15, 4, 5, 0, time.UTC)
	got, err := ResolvePeriod("-30", "-1", now)
	if err != nil {
		t.Fatalf("ResolvePeriod() error = %v", err)
	}
	wantStart := time.Date(2026, time.November, 30, 0, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, time.December, 29, 0, 0, 0, 0, time.UTC)
	if !got.Start.Equal(wantStart) || !got.End.Equal(wantEnd) {
		t.Fatalf("ResolvePeriod() = [%v, %v), want [%v, %v)", got.Start, got.End, wantStart, wantEnd)
	}
}

func TestResolvePeriodAbsoluteAndInvalidEnd(t *testing.T) {
	now := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	got, err := ResolvePeriod("2026-12-01", "2026-12-31", now)
	if err != nil {
		t.Fatalf("ResolvePeriod() error = %v", err)
	}
	wantStart := time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, time.December, 31, 0, 0, 0, 0, time.UTC)
	if !got.Start.Equal(wantStart) || !got.End.Equal(wantEnd) {
		t.Fatalf("ResolvePeriod() = [%v, %v), want [%v, %v)", got.Start, got.End, wantStart, wantEnd)
	}

	if _, err := ResolvePeriod("2026-12-31", "2026-12-01", now); err == nil {
		t.Fatal("ResolvePeriod() accepted end before start")
	}
}

func TestResolveMonthRelativeFromMarch31(t *testing.T) {
	now := time.Date(2026, time.March, 31, 18, 30, 0, 0, time.UTC)
	got, err := ResolveMonth("-1", now)
	if err != nil {
		t.Fatalf("ResolveMonth() error = %v", err)
	}
	wantStart := time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC)
	wantEnd := time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)
	if !got.Start.Equal(wantStart) || !got.End.Equal(wantEnd) {
		t.Fatalf("ResolveMonth() = [%v, %v), want [%v, %v)", got.Start, got.End, wantStart, wantEnd)
	}
}
