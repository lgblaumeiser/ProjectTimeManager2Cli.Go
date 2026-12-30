// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package api

// Activity is an activity returned by the PTM API.
type Activity struct {
	ID           int64  `json:"id"`
	ProjectName  string `json:"projectName"`
	ActivityName string `json:"activityName"`
	ProjectId    string `json:"projectId"`
	ActivityId   string `json:"activityId"`
	Hidden       bool   `json:"hidden"`
}

// NewActivityData is the payload for creating an activity.
type NewActivityData struct {
	ProjectName  string `json:"projectName"`
	ActivityName string `json:"activityName"`
	ProjectId    string `json:"projectId"`
	ActivityId   string `json:"activityId"`
}

// ChangeActivityData is the optional-patch payload for changing an activity.
type ChangeActivityData struct {
	ProjectName  *string `json:"projectName,omitempty"`
	ActivityName *string `json:"activityName,omitempty"`
	ProjectId    *string `json:"projectId,omitempty"`
	ActivityId   *string `json:"activityId,omitempty"`
	Hidden       *bool   `json:"hidden,omitempty"`
}

type Activities []Activity

// Booking is a booking returned by the PTM API.
type Booking struct {
	ID         int64  `json:"id"`
	Bookingday string `json:"bookingday"`
	Starttime  string `json:"starttime"`
	Endtime    string `json:"endtime,omitempty"`
	Activity   int64  `json:"activity"`
	Comment    string `json:"comment,omitempty"`
}

// NewBookingData is the payload for creating a booking.
type NewBookingData struct {
	Bookingday string `json:"bookingday"`
	Starttime  string `json:"starttime"`
	Endtime    string `json:"endtime,omitempty"`
	Activity   int64  `json:"activity"`
	Comment    string `json:"comment,omitempty"`
}

// ChangedBookingData is the optional-patch payload for changing a booking.
type ChangedBookingData struct {
	Bookingday *string `json:"bookingday,omitempty"`
	Starttime  *string `json:"starttime,omitempty"`
	Endtime    *string `json:"endtime,omitempty"`
	Activity   *int64  `json:"activity,omitempty"`
	Comment    *string `json:"comment,omitempty"`
}

// Compatibility names.
type ChangeBookingData = ChangedBookingData

type Bookings []Booking

// AddBreak describes a break to add to a day.
type AddBreak struct {
	Breakday    string `json:"breakday,omitempty"`
	Breakstart  string `json:"breakstart"`
	Breaklength int32  `json:"breaklength,omitempty"`
}

// Analysis is a string table, including an optional single overlap error row.
type Analysis [][]string

// NoContent marks a successful 204 response.
type NoContent struct{}
