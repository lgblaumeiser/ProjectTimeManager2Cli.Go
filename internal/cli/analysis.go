// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/output"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/timeperiod"
)

func isAnalysisCommand(name string) bool {
	switch name {
	case "ha", "hour_analysis", "ac", "activities_analysis", "pa", "projects_analysis":
		return true
	}
	return false
}

func analysisName(name string) (string, bool) {
	switch name {
	case "ha", "hour_analysis":
		return "hours", true
	case "ac", "activities_analysis":
		return "activities", true
	case "pa", "projects_analysis":
		return "projects", true
	}
	return "", false
}

func runAnalysisCommand(args []string, format string, stdout, stderr io.Writer, client *api.Client) int {
	if len(args) == 0 {
		return ExitUsage
	}
	analyzer, ok := analysisName(args[0])
	if !ok {
		return ExitUsage
	}

	for i, arg := range args[1:] {
		_ = i
		if arg == "-h" || arg == "--help" {
			writeAnalysisHelp(stdout, args[0])
			return ExitSuccess
		}
	}

	values, err := parseKeyValues(args[1:])
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return ExitUsage
	}

	startValue, hasDay := firstValue(values, "day", "d")
	monthValue, hasMonth := firstValue(values, "month", "m")
	periodStart, hasPeriodStart := firstValue(values, "period-start", "s")
	periodEnd, hasPeriodEnd := firstValue(values, "period-end", "e")

	selectors := 0
	if hasDay {
		selectors++
	}
	if hasMonth {
		selectors++
	}
	if hasPeriodStart || hasPeriodEnd {
		selectors++
	}
	if selectors != 1 {
		fmt.Fprintln(stderr, "error: analysis requires --day, --month, or --period-start")
		return ExitUsage
	}
	if hasPeriodEnd && !hasPeriodStart {
		fmt.Fprintln(stderr, "error: analysis --period-end requires --period-start")
		return ExitUsage
	}

	now := time.Now()
	var start, end string
	switch {
	case hasDay:
		day, err := timeperiod.ResolveDay(startValue, now)
		if err != nil {
			fmt.Fprintf(stderr, "error: invalid --day: %v\n", err)
			return ExitUsage
		}
		start = day.Format("2006-01-02")
		end = day.AddDate(0, 0, 1).Format("2006-01-02")
	case hasMonth:
		rangeValue, err := timeperiod.ResolveMonth(monthValue, now)
		if err != nil {
			fmt.Fprintf(stderr, "error: invalid --month: %v\n", err)
			return ExitUsage
		}
		start = rangeValue.Start.Format("2006-01-02")
		end = rangeValue.End.Format("2006-01-02")
	case hasPeriodStart && hasPeriodEnd:
		rangeValue, err := timeperiod.ResolvePeriod(periodStart, periodEnd, now)
		if err != nil {
			fmt.Fprintf(stderr, "error: invalid period: %v\n", err)
			return ExitUsage
		}
		start = rangeValue.Start.Format("2006-01-02")
		end = rangeValue.End.Format("2006-01-02")
	case hasPeriodStart:
		resolvedStart, err := timeperiod.ResolveDay(periodStart, now)
		if err != nil {
			fmt.Fprintf(stderr, "error: invalid period: %v\n", err)
			return ExitUsage
		}
		start = resolvedStart.Format("2006-01-02")
		if hasPeriodEnd {
			rangeValue, err := timeperiod.ResolvePeriod(periodStart, periodEnd, now)
			if err != nil {
				fmt.Fprintf(stderr, "error: invalid period: %v\n", err)
				return ExitUsage
			}
			end = rangeValue.End.Format("2006-01-02")
		}
	default:
		fmt.Fprintln(stderr, "error: analysis requires --day, --month, or --period-start")
		return ExitUsage
	}

	var result api.Analysis
	var apiErr error
	if end == "" {
		result, apiErr = client.RunAnalysis(context.Background(), analyzer, start)
	} else {
		result, apiErr = client.RunAnalysis(context.Background(), analyzer, start, end)
	}
	if apiErr != nil {
		return writeAPIError(stderr, apiErr)
	}
	if format == "json" {
		if err := output.JSON(stdout, result); err != nil {
			fmt.Fprintln(stderr, "error: unable to write JSON output")
			return ExitOperational
		}
		return ExitSuccess
	}
	if len(result) == 0 {
		fmt.Fprintln(stdout, "no analysis results")
		return ExitSuccess
	}

	width := 0
	for _, row := range result {
		if len(row) > width {
			width = len(row)
		}
	}
	headers := make([]string, width)
	for i := range headers {
		headers[i] = "Column " + strconv.Itoa(i+1)
	}
	if err := output.Table(stdout, headers, result); err != nil {
		fmt.Fprintln(stderr, "error: unable to write table output")
		return ExitOperational
	}
	return ExitSuccess
}

func writeAnalysisHelp(w io.Writer, name string) {
	fmt.Fprintf(w, "Usage:\n  ptm %s [--month VALUE | --day VALUE | --period-start VALUE --period-end VALUE]\n", name)
	fmt.Fprintln(w, "\nOptions:")
	fmt.Fprintln(w, "  -m, --month VALUE         select an absolute or relative month")
	fmt.Fprintln(w, "  -d, --day VALUE           select an absolute or relative day")
	fmt.Fprintln(w, "  -s, --period-start VALUE  select a period start")
	fmt.Fprintln(w, "  -e, --period-end VALUE    select an exclusive period end")
}
