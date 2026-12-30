// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/output"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/timeperiod"
)

func isBookingCommand(name string) bool {
	switch name {
	case "ab", "db", "cb", "br", "lb", "add_booking", "delete_booking", "change_booking", "add_break", "list_bookings":
		return true
	}
	return false
}

func runBookingCommand(args []string, format string, stdout, stderr io.Writer, client *api.Client) int {
	if len(args) == 0 {
		return ExitUsage
	}
	name := args[0]
	rest := args[1:]
	for _, arg := range rest {
		if arg == "-h" || arg == "--help" {
			writeBookingHelp(stdout, name)
			return ExitSuccess
		}
	}

	ctx := context.Background()
	switch name {
	case "lb", "list_bookings":
		day, until, err := resolveBookingListPeriod(rest, time.Now())
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		bookings, err := client.ListBookings(ctx, day, until)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		return renderBookings(format, stdout, stderr, bookings)

	case "ab", "add_booking":
		values, err := parseKeyValues(rest)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		if len(values) == 0 && len(rest) >= 3 {
			values["day"] = rest[0]
			values["start"] = rest[1]
			values["activity"] = rest[2]
			if len(rest) >= 4 {
				values["end"] = rest[3]
			}
			if len(rest) >= 5 {
				values["comment"] = rest[4]
			}
		}
		day, okD := firstValue(values, "day", "booking-day", "bookingday", "date")
		start, okS := firstValue(values, "start", "start-time", "starttime", "time")
		activityText, okA := firstValue(values, "activity", "activity-id", "activity_id")
		if !okD || !okS || !okA {
			fmt.Fprintln(stderr, "error: add_booking requires --day, --start and --activity")
			return ExitUsage
		}
		resolvedDay, err := timeperiod.ResolveDay(day, time.Now())
		if err != nil {
			fmt.Fprintf(stderr, "error: invalid booking day: %v\n", err)
			return ExitUsage
		}
		day = resolvedDay.Format("2006-01-02")
		if err := validateTime(start); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		activityID, err := strconv.ParseInt(activityText, 10, 64)
		if err != nil || activityID <= 0 {
			fmt.Fprintln(stderr, "error: --activity requires a positive integer")
			return ExitUsage
		}
		data := api.NewBookingData{Bookingday: day, Starttime: start, Activity: activityID}
		if v, ok := firstValue(values, "end", "end-time", "endtime"); ok {
			if err := validateEndTime(v); err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return ExitUsage
			}
			data.Endtime = v
		}
		if v, ok := firstValue(values, "comment"); ok {
			data.Comment = v
		}
		created, err := client.CreateBooking(ctx, data)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		return renderBooking(format, stdout, stderr, created)

	case "db", "delete_booking":
		if len(rest) == 0 {
			fmt.Fprintln(stderr, "error: delete_booking requires a booking ID")
			return ExitUsage
		}
		idText := rest[0]
		id, err := strconv.ParseInt(idText, 10, 64)
		if err != nil || id <= 0 {
			fmt.Fprintln(stderr, "error: delete_booking requires a positive booking ID")
			return ExitUsage
		}
		deleted, err := client.DeleteBooking(ctx, id)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		if !deleted {
			fmt.Fprintln(stderr, "error: delete_booking returned no 204 response")
			return ExitOperational
		}
		if format == "json" {
			if err := output.JSON(stdout, nil); err != nil {
				return ExitOperational
			}
			return ExitSuccess
		}
		fmt.Fprintln(stdout, "deleted")
		return ExitSuccess

	case "cb", "change_booking":
		if len(rest) == 0 {
			fmt.Fprintln(stderr, "error: change_booking requires a booking ID")
			return ExitUsage
		}
		idText := rest[0]
		values, err := parseKeyValues(rest)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		if strings.HasPrefix(idText, "-") {
			idText, _ = firstValue(values, "id", "booking-id", "booking_id")
		}
		id, err := strconv.ParseInt(idText, 10, 64)
		if err != nil || id <= 0 {
			fmt.Fprintln(stderr, "error: change_booking requires a positive booking ID")
			return ExitUsage
		}
		data := api.ChangedBookingData{}
		changed := false
		if v, ok := firstValue(values, "day", "booking-day", "bookingday", "date"); ok {
			resolved, err := timeperiod.ResolveDay(v, time.Now())
			if err != nil {
				fmt.Fprintf(stderr, "error: invalid booking day: %v\n", err)
				return ExitUsage
			}
			sv := resolved.Format("2006-01-02")
			data.Bookingday = &sv
			changed = true
		}
		if v, ok := firstValue(values, "start", "start-time", "starttime", "time"); ok {
			if err := validateTime(v); err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return ExitUsage
			}
			data.Starttime = &v
			changed = true
		}
		if v, ok := firstValue(values, "end", "end-time", "endtime"); ok {
			if err := validateEndTime(v); err != nil {
				fmt.Fprintf(stderr, "error: %v\n", err)
				return ExitUsage
			}
			data.Endtime = &v
			changed = true
		}
		if v, ok := firstValue(values, "activity", "activity-id", "activity_id"); ok {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil || n <= 0 {
				fmt.Fprintln(stderr, "error: --activity requires a positive integer")
				return ExitUsage
			}
			data.Activity = &n
			changed = true
		}
		if v, ok := firstValue(values, "comment"); ok {
			data.Comment = &v
			changed = true
		}
		if !changed {
			fmt.Fprintln(stderr, "error: change_booking requires at least one field")
			return ExitUsage
		}
		updated, err := client.ChangeBooking(ctx, id, data)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		return renderBooking(format, stdout, stderr, updated)

	case "br", "add_break":
		values, err := parseKeyValues(rest)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		start, ok := firstValue(values, "start", "start-time", "break-start", "breakstart", "time")
		if !ok {
			fmt.Fprintln(stderr, "error: add_break requires --start")
			return ExitUsage
		}
		if err := validateTime(start); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		data := api.AddBreak{Breakstart: start}
		if v, ok := firstValue(values, "day", "break-day", "breakday", "date"); ok {
			resolved, err := timeperiod.ResolveDay(v, time.Now())
			if err != nil {
				fmt.Fprintf(stderr, "error: invalid break day: %v\n", err)
				return ExitUsage
			}
			data.Breakday = resolved.Format("2006-01-02")
		}
		if v, ok := firstValue(values, "length", "break-length", "breaklength"); ok {
			n, err := strconv.ParseInt(v, 10, 32)
			if err != nil || n <= 0 {
				fmt.Fprintln(stderr, "error: --length requires a positive integer")
				return ExitUsage
			}
			data.Breaklength = int32(n)
		} else {
			data.Breaklength = 30
		}
		bookings, err := client.AddBreak(ctx, data)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		return renderBookings(format, stdout, stderr, bookings)
	}
	return ExitUsage
}

func resolveBookingListPeriod(args []string, now time.Time) (string, string, error) {
	if len(args) == 0 {
		return now.Format("2006-01-02"), "", nil
	}
	seen := make(map[string]string)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-h" || arg == "--help" {
			continue
		}
		if strings.HasPrefix(arg, "--") || strings.HasPrefix(arg, "-") {
			key := strings.TrimLeft(arg, "-")
			if strings.Contains(key, "=") {
				parts := strings.SplitN(key, "=", 2)
				seen[parts[0]] = parts[1]
				continue
			}
			if i+1 >= len(args) {
				return "", "", fmt.Errorf("%s requires a value", arg)
			}
			i++
			seen[key] = args[i]
		}
	}
	if v, ok := seen["day"]; ok {
		d, err := timeperiod.ResolveDay(v, now)
		if err != nil {
			return "", "", err
		}
		if u, ok := seen["until"]; ok {
			e, err := timeperiod.ResolveDay(u, now)
			if err != nil {
				return "", "", err
			}
			return d.Format("2006-01-02"), e.Format("2006-01-02"), nil
		}
		return d.Format("2006-01-02"), "", nil
	}
	if v, ok := seen["d"]; ok {
		d, err := timeperiod.ResolveDay(v, now)
		if err != nil {
			return "", "", err
		}
		return d.Format("2006-01-02"), "", nil
	}
	if v, ok := seen["month"]; ok {
		r, err := timeperiod.ResolveMonth(v, now)
		if err != nil {
			return "", "", err
		}
		return r.Start.Format("2006-01-02"), r.End.Format("2006-01-02"), nil
	}
	if v, ok := seen["m"]; ok {
		r, err := timeperiod.ResolveMonth(v, now)
		if err != nil {
			return "", "", err
		}
		return r.Start.Format("2006-01-02"), r.End.Format("2006-01-02"), nil
	}
	if s, ok := seen["period-start"]; ok {
		if e, oke := seen["period-end"]; oke {
			r, err := timeperiod.ResolvePeriod(s, e, now)
			if err != nil {
				return "", "", err
			}
			return r.Start.Format("2006-01-02"), r.End.Format("2006-01-02"), nil
		}
		d, err := timeperiod.ResolveDay(s, now)
		if err != nil {
			return "", "", err
		}
		return d.Format("2006-01-02"), "", nil
	}
	if s, ok := seen["s"]; ok {
		if e, oke := seen["e"]; oke {
			r, err := timeperiod.ResolvePeriod(s, e, now)
			if err != nil {
				return "", "", err
			}
			return r.Start.Format("2006-01-02"), r.End.Format("2006-01-02"), nil
		}
		d, err := timeperiod.ResolveDay(s, now)
		if err != nil {
			return "", "", err
		}
		return d.Format("2006-01-02"), "", nil
	}
	return now.Format("2006-01-02"), "", nil
}

func validateTime(value string) error {
	parsed, err := time.Parse("15:04", value)
	if err != nil || parsed.Format("15:04") != value {
		return fmt.Errorf("invalid time %q (expected HH:mm)", value)
	}
	return nil
}
func validateEndTime(value string) error {
	if value == "24:00" {
		return nil
	}
	return validateTime(value)
}

func renderBookings(format string, stdout, stderr io.Writer, bookings api.Bookings) int {
	if format == "json" {
		if err := output.JSON(stdout, bookings); err != nil {
			fmt.Fprintln(stderr, "error: unable to write JSON output")
			return ExitOperational
		}
		return ExitSuccess
	}
	rows := make([][]string, 0, len(bookings))
	for _, b := range bookings {
		rows = append(rows, []string{strconv.FormatInt(b.ID, 10), b.Bookingday, b.Starttime, b.Endtime, strconv.FormatInt(b.Activity, 10), b.Comment})
	}
	if err := output.Table(stdout, []string{"ID", "Bookingday", "Starttime", "Endtime", "Activity", "Comment"}, rows); err != nil {
		fmt.Fprintln(stderr, "error: unable to write table output")
		return ExitOperational
	}
	return ExitSuccess
}
func renderBooking(format string, stdout, stderr io.Writer, booking *api.Booking) int {
	if booking == nil {
		return ExitOperational
	}
	return renderBookings(format, stdout, stderr, api.Bookings{*booking})
}

func writeAPIError(stderr io.Writer, err error) int {
	var httpErr *api.HTTPError
	if api.AsHTTPError(err, &httpErr) {
		api.SanitizeHTTPError(httpErr)
		fmt.Fprintf(stderr, "error: %s\n", httpErr.Message)
		if httpErr.StatusCode == 401 || httpErr.StatusCode == 403 {
			fmt.Fprintln(stderr, "Run 'ptm login' to authenticate.")
			return ExitAuth
		}
		if httpErr.StatusCode == 400 || httpErr.StatusCode == 404 {
			return ExitUsage
		}
		return ExitOperational
	}
	fmt.Fprintf(stderr, "error: %v\n", err)
	return ExitOperational
}

func writeBookingHelp(w io.Writer, name string) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintf(w, "  ptm %s [options]\n", name)
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --day VALUE")
	fmt.Fprintln(w, "  --start HH:mm")
	fmt.Fprintln(w, "  --end HH:mm|24:00")
	fmt.Fprintln(w, "  --activity ID")
	fmt.Fprintln(w, "  --comment TEXT")
	fmt.Fprintln(w, "  --length MINUTES")
}
