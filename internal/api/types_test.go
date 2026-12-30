// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"testing"
)

func TestTypedDTOJSONFields(t *testing.T) {
	payload := []byte(`{"projectName":"PTM","activityName":"Coding","projectId":"P","activityId":"A"}`)
	var activity NewActivityData
	if err := json.Unmarshal(payload, &activity); err != nil {
		t.Fatal(err)
	}
	if activity.ProjectName != "PTM" || activity.ProjectId != "P" {
		t.Fatalf("activity = %#v", activity)
	}

	var booking NewBookingData
	if err := json.Unmarshal([]byte(`{"bookingday":"2026-12-30","starttime":"09:00","activity":7}`), &booking); err != nil {
		t.Fatal(err)
	}
	if booking.Bookingday != "2026-12-30" || booking.Activity != 7 {
		t.Fatalf("booking = %#v", booking)
	}
}

func TestAnalysisRows(t *testing.T) {
	var analysis Analysis
	if err := json.Unmarshal([]byte(`[["Error","2026-12-29: Bookings 12 and 15 overlap."]]`), &analysis); err != nil {
		t.Fatal(err)
	}
	if len(analysis) != 1 || analysis[0][0] != "Error" {
		t.Fatalf("analysis = %#v", analysis)
	}
}
