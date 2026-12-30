// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/output"
)

func isActivityCommand(name string) bool {
	switch name {
	case "aa", "ca", "da", "la", "add_activity", "change_activity", "delete_activity", "list_activities":
		return true
	}
	return false
}

func runActivityCommand(args []string, format string, stdout, stderr io.Writer, client *api.Client) int {
	if len(args) == 0 {
		return ExitUsage
	}
	name := args[0]
	rest := args[1:]
	for i, arg := range rest {
		if arg == "-h" || arg == "--help" {
			writeActivityHelp(stdout, name)
			return ExitSuccess
		}
		_ = i
	}

	switch name {
	case "la", "list_activities":
		includeHidden, err := parseActivityListOptions(rest)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		activities, err := client.ListActivities(context.Background(), includeHidden)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		if format == "json" {
			if err := output.JSON(stdout, activities); err != nil {
				fmt.Fprintln(stderr, "error: unable to write JSON output")
				return ExitOperational
			}
		} else {
			rows := make([][]string, 0, len(activities))
			for _, a := range activities {
				rows = append(rows, []string{strconv.FormatInt(a.ID, 10), a.ProjectName, a.ActivityName, a.ProjectId, a.ActivityId, strconv.FormatBool(a.Hidden)})
			}
			if err := output.Table(stdout, []string{"ID", "ProjectName", "ActivityName", "ProjectID", "ActivityID", "Hidden"}, rows); err != nil {
				fmt.Fprintln(stderr, "error: unable to write table output")
				return ExitOperational
			}
		}
		return ExitSuccess

	case "aa", "add_activity":
		values, err := parseKeyValues(rest)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		if len(values) == 0 && len(rest) >= 4 {
			values["project-name"] = rest[0]
			values["activity-name"] = rest[1]
			values["project-id"] = rest[2]
			values["activity-id"] = rest[3]
		}
		projectName, okPN := firstValue(values, "project-name", "project_name", "pn", "project")
		activityName, okAN := firstValue(values, "activity-name", "activity_name", "an", "name")
		projectID, okPI := firstValue(values, "project-id", "project_id", "pid")
		activityID, okAI := firstValue(values, "activity-id", "activity_id", "aid")
		if !okPN || !okAN || !okPI || !okAI {
			fmt.Fprintln(stderr, "error: add_activity requires --project-name, --activity-name, --project-id and --activity-id")
			return ExitUsage
		}
		created, err := client.CreateActivity(context.Background(), api.NewActivityData{ProjectName: projectName, ActivityName: activityName, ProjectId: projectID, ActivityId: activityID})
		if err != nil {
			return writeAPIError(stderr, err)
		}
		return renderActivityResult(format, stdout, stderr, created)

	case "ca", "change_activity":
		if len(rest) == 0 {
			fmt.Fprintln(stderr, "error: change_activity requires an activity ID")
			return ExitUsage
		}
		idText := rest[0]
		if strings.HasPrefix(idText, "-") || strings.HasPrefix(idText, "--") {
			idText = ""
		}
		values, err := parseKeyValues(rest)
		if err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return ExitUsage
		}
		if idText == "" {
			idText, _ = firstValue(values, "id", "activity-id", "activity_id")
		}
		id, err := strconv.ParseInt(idText, 10, 64)
		if err != nil || id <= 0 {
			fmt.Fprintln(stderr, "error: change_activity requires a positive activity ID")
			return ExitUsage
		}
		data := api.ChangeActivityData{}
		changed := false
		if v, ok := firstValue(values, "project-name", "project_name", "project"); ok {
			data.ProjectName = &v
			changed = true
		}
		if v, ok := firstValue(values, "activity-name", "activity_name", "name"); ok {
			data.ActivityName = &v
			changed = true
		}
		if v, ok := firstValue(values, "project-id", "project_id", "pid"); ok {
			data.ProjectId = &v
			changed = true
		}
		if v, ok := firstValue(values, "activity-id", "activity_id", "aid"); ok {
			data.ActivityId = &v
			changed = true
		}
		if v, ok := firstValue(values, "hidden"); ok {
			b, err := strconv.ParseBool(v)
			if err != nil {
				fmt.Fprintln(stderr, "error: --hidden requires true or false")
				return ExitUsage
			}
			data.Hidden = &b
			changed = true
		}
		if !changed {
			fmt.Fprintln(stderr, "error: change_activity requires at least one field")
			return ExitUsage
		}
		updated, err := client.ChangeActivity(context.Background(), id, data)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		return renderActivityResult(format, stdout, stderr, updated)

	case "da", "delete_activity":
		if len(rest) == 0 {
			fmt.Fprintln(stderr, "error: delete_activity requires an activity ID")
			return ExitUsage
		}
		id, err := strconv.ParseInt(rest[0], 10, 64)
		if err != nil || id <= 0 {
			fmt.Fprintln(stderr, "error: delete_activity requires a positive activity ID")
			return ExitUsage
		}
		deleted, err := client.DeleteActivity(context.Background(), id)
		if err != nil {
			return writeAPIError(stderr, err)
		}
		if !deleted {
			fmt.Fprintln(stderr, "error: delete_activity returned no 204 response")
			return ExitOperational
		}
		if format == "json" {
			if err := output.JSON(stdout, map[string]any{"success": true}); err != nil {
				return ExitOperational
			}
			return ExitSuccess
		}
		fmt.Fprintln(stdout, "deleted")
		return ExitSuccess
	}
	return ExitUsage
}

func parseActivityListOptions(rest []string) (bool, error) {
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if arg == "--hidden" || arg == "-h" || arg == "--help" {
			if arg == "--hidden" && i+1 < len(rest) {
				b, err := strconv.ParseBool(rest[i+1])
				if err != nil {
					return false, fmt.Errorf("--hidden requires true or false")
				}
				return b, nil
			}
			continue
		}
		if arg == "--include-hidden" || arg == "--all" {
			return true, nil
		}
		if strings.HasPrefix(arg, "--hidden=") {
			b, err := strconv.ParseBool(strings.TrimPrefix(arg, "--hidden="))
			if err != nil {
				return false, fmt.Errorf("--hidden requires true or false")
			}
			return b, nil
		}
	}
	return false, nil
}

func parseKeyValues(args []string) (map[string]string, error) {
	values := make(map[string]string)
	positionalCount := 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			key := strings.TrimLeft(arg, "-")
			if strings.Contains(key, "=") {
				parts := strings.SplitN(key, "=", 2)
				values[parts[0]] = parts[1]
				continue
			}
			if i+1 >= len(args) {
				return nil, fmt.Errorf("%s requires a value", arg)
			}
			values[key] = args[i+1]
			i++
		} else {
			positionalCount++
			if positionalCount > 1 {
				continue
			}
		}
	}
	return values, nil
}

func firstValue(values map[string]string, names ...string) (string, bool) {
	for _, name := range names {
		if v, ok := values[name]; ok {
			return v, true
		}
	}
	return "", false
}

func renderActivityResult(format string, stdout, stderr io.Writer, activity *api.Activity) int {
	if format == "json" {
		if err := output.JSON(stdout, activity); err != nil {
			fmt.Fprintln(stderr, "error: unable to write JSON output")
			return ExitOperational
		}
		return ExitSuccess
	}
	rows := [][]string{{strconv.FormatInt(activity.ID, 10), activity.ProjectName, activity.ActivityName, activity.ProjectId, activity.ActivityId, strconv.FormatBool(activity.Hidden)}}
	if err := output.Table(stdout, []string{"ID", "ProjectName", "ActivityName", "ProjectID", "ActivityID", "Hidden"}, rows); err != nil {
		fmt.Fprintln(stderr, "error: unable to write table output")
		return ExitOperational
	}
	return ExitSuccess
}

func writeActivityHelp(w io.Writer, name string) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintf(w, "  ptm %s [options]\n", name)
	fmt.Fprintln(w, "Options:")
	fmt.Fprintln(w, "  --project-name VALUE")
	fmt.Fprintln(w, "  --activity-name VALUE")
	fmt.Fprintln(w, "  --project-id VALUE")
	fmt.Fprintln(w, "  --activity-id VALUE")
	fmt.Fprintln(w, "  --hidden=true|false")
}
