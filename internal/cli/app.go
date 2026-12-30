// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/api"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/auth"
	"github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/config"
	appdocker "github.com/lgblaumeiser/ProjectTimeManager2Cli.Go/internal/docker"
)

type App struct {
	version          string
	apiClient        *api.Client
	backendCommander appdocker.Commander
	stdin            io.Reader
}

func NewApp(version string) *App {
	return &App{version: version, stdin: os.Stdin}
}

// SetAPIClient overrides API client construction for testability.
func (a *App) SetAPIClient(client *api.Client) {
	a.apiClient = client
}

var dateOptions = map[string]bool{
	"--day": true, "-d": true,
	"--month": true, "-m": true,
	"--period-start": true, "-s": true,
	"--period-end": true, "-e": true,
	"--week": true, "-w": true,
}

func (a *App) Run(args []string, stdout, stderr io.Writer) int {
	format := "table"
	configPath := ""
	apiURL := ""
	filtered := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--api-url":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --api-url requires a URL")
				return ExitUsage
			}
			apiURL = args[i+1]
			i++
		case strings.HasPrefix(arg, "--api-url="):
			apiURL = strings.TrimPrefix(arg, "--api-url=")
		case arg == "--config":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --config requires a path")
				return ExitUsage
			}
			configPath = args[i+1]
			i++
		case strings.HasPrefix(arg, "--config="):
			configPath = strings.TrimPrefix(arg, "--config=")
		case arg == "--format":
			if i+1 >= len(args) {
				fmt.Fprintln(stderr, "error: --format requires table or json")
				return ExitUsage
			}
			format = args[i+1]
			if format != "table" && format != "json" {
				fmt.Fprintf(stderr, "error: unsupported format %q (use table or json)\n", format)
				return ExitUsage
			}
			i++
		case strings.HasPrefix(arg, "--format="):
			format = strings.TrimPrefix(arg, "--format=")
			if format != "table" && format != "json" {
				fmt.Fprintf(stderr, "error: unsupported format %q (use table or json)\n", format)
				return ExitUsage
			}
		default:
			filtered = append(filtered, arg)
		}
	}

	if len(filtered) == 0 {
		writeGlobalHelp(stdout, a.version)
		return ExitSuccess
	}

	if filtered[0] == "--version" {
		if len(filtered) != 1 {
			fmt.Fprintln(stderr, "error: --version accepts no arguments")
			return ExitUsage
		}
		fmt.Fprintln(stdout, a.version)
		return ExitSuccess
	}

	if filtered[0] == "-h" || filtered[0] == "--help" {
		writeGlobalHelp(stdout, a.version)
		return ExitSuccess
	}

	if filtered[0] == "lb" || filtered[0] == "list_bookings" {
		seen := make(map[string]bool)
		for i := 1; i < len(filtered); i++ {
			arg := filtered[i]
			if arg == "-h" || arg == "--help" {
				return runBookingCommand(filtered, format, stdout, stderr, nil)
			}
			if equalsDateOption(arg) {
				fmt.Fprintln(stderr, "error: date options require separate option and value syntax (for example --day -1)")
				return ExitUsage
			}
			if dateOptions[arg] {
				if i+1 >= len(filtered) {
					fmt.Fprintf(stderr, "error: %s requires a value\n", arg)
					return ExitUsage
				}
				value := filtered[i+1]
				if !validDateOptionValue(arg, value) {
					fmt.Fprintf(stderr, "error: invalid value %q for %s\n", value, arg)
					return ExitUsage
				}

				canonical := canonicalDateOption(arg)
				if seen[canonical] {
					fmt.Fprintf(stderr, "error: conflicting or duplicate date option %s\n", arg)
					return ExitUsage
				}
				seen[canonical] = true

				if hasConflictingDateShortcuts(seen) {
					fmt.Fprintln(stderr, "error: --month, --day and --week are mutually exclusive and cannot be combined with --period-start or --period-end")
					return ExitUsage
				}
				i++
				continue
			}
			fmt.Fprintf(stderr, "error: unknown option %q for lb\n", arg)
			return ExitUsage
		}
		if !a.resolveProtectedCredentials(configPath, stderr) {
			return ExitAuth
		}
		var client *api.Client
		if a.apiClient != nil {
			client = a.apiClient
		} else {
			var err error
			client, err = newTask6APIClient(configPath, apiURL)
			if err != nil {
				fmt.Fprintln(stderr, "error: unable to load API configuration")
				return ExitOperational
			}
		}
		return runBookingCommand(filtered, format, stdout, stderr, client)
	}

	if isActivityCommand(filtered[0]) || isBookingCommand(filtered[0]) {
		for i := 1; i < len(filtered); i++ {
			arg := filtered[i]
			if equalsDateOption(arg) {
				fmt.Fprintln(stderr, "error: date options require separate option and value syntax (for example --day -1)")
				return ExitUsage
			}
		}

		if isBookingCommand(filtered[0]) {
			seen := make(map[string]bool)
			for i := 1; i < len(filtered); i++ {
				arg := filtered[i]
				if arg == "-h" || arg == "--help" {
					return runBookingCommand(filtered, format, stdout, stderr, nil)
				}
				if dateOptions[arg] {
					if i+1 >= len(filtered) {
						fmt.Fprintf(stderr, "error: %s requires a value\n", arg)
						return ExitUsage
					}
					value := filtered[i+1]
					if !validDateOptionValue(arg, value) {
						fmt.Fprintf(stderr, "error: invalid value %q for %s\n", value, arg)
						return ExitUsage
					}
					canonical := canonicalDateOption(arg)
					if seen[canonical] {
						fmt.Fprintf(stderr, "error: conflicting or duplicate date option %s\n", arg)
						return ExitUsage
					}
					seen[canonical] = true
					if hasConflictingDateShortcuts(seen) {
						fmt.Fprintln(stderr, "error: --month, --day and --week are mutually exclusive and cannot be combined with --period-start or --period-end")
						return ExitUsage
					}
					i++
				}
			}
		}

		for i := 1; i < len(filtered); i++ {
			if filtered[i] == "-h" || filtered[i] == "--help" {
				if isActivityCommand(filtered[0]) {
					return runActivityCommand(filtered, format, stdout, stderr, nil)
				}
				return runBookingCommand(filtered, format, stdout, stderr, nil)
			}
		}

		if !a.resolveProtectedCredentials(configPath, stderr) {
			return ExitAuth
		}
		var client *api.Client
		if a.apiClient != nil {
			client = a.apiClient
		} else {
			var err error
			client, err = newTask6APIClient(configPath, apiURL)
			if err != nil {
				fmt.Fprintln(stderr, "error: unable to load API configuration")
				return ExitOperational
			}
		}
		if isActivityCommand(filtered[0]) {
			return runActivityCommand(filtered, format, stdout, stderr, client)
		}
		return runBookingCommand(filtered, format, stdout, stderr, client)
	}

	if isAnalysisCommand(filtered[0]) {
		seen := make(map[string]bool)
		for i := 1; i < len(filtered); i++ {
			arg := filtered[i]
			if arg == "-h" || arg == "--help" {
				return runAnalysisCommand(filtered, format, stdout, stderr, nil)
			}
			if equalsDateOption(arg) {
				fmt.Fprintln(stderr, "error: date options require separate option and value syntax (for example --month -1)")
				return ExitUsage
			}
			if dateOptions[arg] {
				if i+1 >= len(filtered) {
					fmt.Fprintf(stderr, "error: %s requires a value\n", arg)
					return ExitUsage
				}
				value := filtered[i+1]
				if !validDateOptionValue(arg, value) {
					fmt.Fprintf(stderr, "error: invalid value %q for %s\n", value, arg)
					return ExitUsage
				}
				canonical := canonicalDateOption(arg)
				if seen[canonical] {
					fmt.Fprintf(stderr, "error: conflicting or duplicate date option %s\n", arg)
					return ExitUsage
				}
				seen[canonical] = true
				if hasConflictingDateShortcuts(seen) {
					fmt.Fprintln(stderr, "error: --month, --day and --week are mutually exclusive and cannot be combined with --period-start or --period-end")
					return ExitUsage
				}
				i++
				continue
			}
			fmt.Fprintf(stderr, "error: unknown option %q for %s\n", arg, filtered[0])
			return ExitUsage
		}
		if !a.resolveProtectedCredentials(configPath, stderr) {
			return ExitAuth
		}
		client, err := newTask6APIClient(configPath, apiURL)
		if err != nil {
			fmt.Fprintln(stderr, "error: unable to load API configuration")
			return ExitOperational
		}
		return runAnalysisCommand(filtered, format, stdout, stderr, client)
	}

	if filtered[0] == "backup" || filtered[0] == "restore" || filtered[0] == "licenses" {
		for i := 1; i < len(filtered); i++ {
			if filtered[i] == "-h" || filtered[i] == "--help" {
				return runInfrastructureCommand(filtered, format, stdout, stderr, nil)
			}
		}
		if filtered[0] == "licenses" {
			var client *api.Client
			if a.apiClient != nil {
				client = a.apiClient
			} else {
				var err error
				client, err = newPublicAPIClient(configPath, apiURL)
				if err != nil {
					fmt.Fprintln(stderr, "error: unable to load API configuration")
					return ExitOperational
				}
			}
			return runInfrastructureCommand(filtered, format, stdout, stderr, client)
		}
		if !a.resolveProtectedCredentials(configPath, stderr) {
			return ExitAuth
		}
		client, err := newTask6APIClient(configPath, apiURL)
		if err != nil {
			fmt.Fprintln(stderr, "error: unable to load API configuration")
			return ExitOperational
		}
		return runInfrastructureCommand(filtered, format, stdout, stderr, client)
	}

	if filtered[0] == "login" {
		if len(filtered) == 2 && filtered[1] == "status" {
			credentials, err := auth.LoadCredentials(defaultCredentialsPath())
			if err != nil {
				credentials = auth.Credentials{}
			}
			now := time.Now()
			accessUsable := credentials.AccessToken != "" && (credentials.AccessExpiry.IsZero() || now.Before(credentials.AccessExpiry))
			refreshConfigured := credentials.RefreshToken != ""
			if format == "json" {
				_ = json.NewEncoder(stdout).Encode(map[string]any{"logged_in": accessUsable, "access_usable": accessUsable, "refresh_configured": refreshConfigured})
			} else if accessUsable {
				fmt.Fprintln(stdout, "logged in")
				fmt.Fprintf(stdout, "access usable: yes\nrefresh configured: %t\n", refreshConfigured)
			} else {
				fmt.Fprintln(stdout, "login required")
				fmt.Fprintf(stdout, "access usable: no\nrefresh configured: %t\n", refreshConfigured)
			}
			return ExitSuccess
		}
		if len(filtered) != 1 {
			fmt.Fprintln(stderr, "error: login accepts no arguments")
			return ExitUsage
		}
		cfg, err := config.Load(configPath)
		if err != nil {
			fmt.Fprintln(stderr, "error: unable to load configuration")
			return ExitOperational
		}
		store := &auth.FileCredentialStore{Path: defaultCredentialsPath()}
		if _, err := auth.Login(context.Background(), cfg, store); err != nil {
			fmt.Fprintf(stderr, "error: login failed: %v\n", safeAuthError(err))
			return ExitAuth
		}
		fmt.Fprintln(stdout, "login successful")
		return ExitSuccess
	}

	if filtered[0] == "logout" {
		if len(filtered) != 1 {
			fmt.Fprintln(stderr, "error: logout accepts no arguments")
			return ExitUsage
		}
		if err := auth.DeleteCredentials(defaultCredentialsPath()); err != nil {
			fmt.Fprintln(stderr, "error: unable to delete local credentials")
			return ExitOperational
		}
		fmt.Fprintln(stdout, "Logged out")
		return ExitSuccess
	}

	if filtered[0] == "backend" {
		commander := a.backendCommander
		var readyProbe func(context.Context, string) error
		if commander == nil {
			commander = appdocker.NewCommand()
		} else {
			readyProbe = func(context.Context, string) error { return nil }
		}
		return runBackendCommand(filtered, configPath, apiURL, a.stdin, commander, readyProbe, stdout, stderr)
	}

	if filtered[0] == "status" {
		if len(filtered) != 1 {
			fmt.Fprintln(stderr, "error: status accepts no arguments")
			return ExitUsage
		}
		credentials, err := auth.LoadCredentials(defaultCredentialsPath())
		if err != nil || credentials.AccessToken == "" {
			fmt.Fprintln(stdout, "logged out")
			return ExitSuccess
		}
		if !credentials.AccessExpiry.IsZero() && !time.Now().Before(credentials.AccessExpiry) {
			fmt.Fprintln(stdout, "login required")
			return ExitSuccess
		}
		fmt.Fprintln(stdout, "logged in")
		return ExitSuccess
	}

	if filtered[0] == "help" {
		if len(filtered) != 1 {
			fmt.Fprintln(stderr, "error: help accepts no arguments")
			return ExitUsage
		}
		writeGlobalHelp(stdout, a.version)
		return ExitSuccess
	}

	fmt.Fprintf(stderr, "error: unknown command %q\n", filtered[0])
	fmt.Fprintln(stderr, "Run 'ptm --help' for usage.")
	_ = format
	return ExitUsage
}

func equalsDateOption(arg string) bool {
	option, _, found := strings.Cut(arg, "=")
	return found && dateOptions[option]
}

func validDateOptionValue(option, value string) bool {
	canonical := canonicalDateOption(option)
	if canonical == "week" && strings.HasPrefix(value, "-") {
		return false
	}
	if strings.HasPrefix(value, "-") {
		if value == "-0" {
			return false
		}
		n, err := strconv.Atoi(value)
		return err == nil && n < 0
	}
	if option == "--month" || option == "-m" {
		if _, err := time.Parse("2006-01", value); err == nil {
			return len(value) == len("2006-01")
		}
		return false
	}
	if _, err := time.Parse("2006-01-02", value); err == nil {
		return len(value) == len("2006-01-02")
	}
	return false
}

func canonicalDateOption(option string) string {
	switch option {
	case "--day", "-d":
		return "day"
	case "--month", "-m":
		return "month"
	case "--period-start", "-s":
		return "period-start"
	case "--period-end", "-e":
		return "period-end"
	case "--week", "-w":
		return "week"
	default:
		return option
	}
}

func hasConflictingDateShortcuts(seen map[string]bool) bool {
	selectorCount := 0
	for _, name := range []string{"day", "month", "week"} {
		if seen[name] {
			selectorCount++
		}
	}
	if selectorCount > 1 {
		return true
	}
	if selectorCount == 1 && (seen["period-start"] || seen["period-end"]) {
		return true
	}
	return false
}

func writeGlobalHelp(w io.Writer, version string) {
	fmt.Fprintf(w, "ptm %s\n\n", version)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ptm [--format table|json] <command> [options]")
	fmt.Fprintln(w, "  ptm -h | --help")
	fmt.Fprintln(w, "\nCommands:")
	fmt.Fprintln(w, "  aa, add_activity       add an activity")
	fmt.Fprintln(w, "  ca, change_activity    change an activity")
	fmt.Fprintln(w, "  la, list_activities    list activities")
	fmt.Fprintln(w, "  da, delete_activity    delete an activity")
	fmt.Fprintln(w, "  ab, add_booking        add a booking")
	fmt.Fprintln(w, "  db, delete_booking     delete a booking")
	fmt.Fprintln(w, "  cb, change_booking     change a booking")
	fmt.Fprintln(w, "  br, add_break          add a break")
	fmt.Fprintln(w, "  lb, list_bookings      list bookings")
	fmt.Fprintln(w, "  ha, hour_analysis      run hour analysis")
	fmt.Fprintln(w, "  ac, activities_analysis  run activities analysis")
	fmt.Fprintln(w, "  pa, projects_analysis    run projects analysis")
	fmt.Fprintln(w, "  backup                download a backup ZIP")
	fmt.Fprintln(w, "  restore <archive>     restore a backup ZIP")
	fmt.Fprintln(w, "  licenses              show license notices")
	fmt.Fprintln(w, "  login             authorize with Pocket ID")
	fmt.Fprintln(w, "  login status      show local credential status")
	fmt.Fprintln(w, "  status            show local credential status")
	fmt.Fprintln(w, "  logout            delete local credentials")
	fmt.Fprintln(w, "  backend configure|start|stop|status|logs  manage the local backend stack")
	fmt.Fprintln(w, "\nGlobal options:")
	fmt.Fprintln(w, "  -h, --help        show help")
	fmt.Fprintln(w, "  --format table|json  select output format")
}

func writeLBHelp(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ptm lb [--day YYYY-MM-DD | --day -1]")
	fmt.Fprintln(w, "\nOptions:")
	fmt.Fprintln(w, "  -d, --day VALUE   select a day")
	fmt.Fprintln(w, "  -h, --help        show help")
}

func defaultCredentialsPath() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".ptm", "credentials.json")
	}
	return filepath.Join(".ptm", "credentials.json")
}

func safeAuthError(err error) string {
	if err == nil {
		return "authentication failed"
	}
	return err.Error()
}

func (a *App) resolveProtectedCredentials(configPath string, stderr io.Writer) bool {
	credentials, err := auth.LoadCredentials(defaultCredentialsPath())
	if err != nil || credentials.AccessToken == "" {
		fmt.Fprintln(stderr, "login required")
		return false
	}

	now := time.Now()
	if !credentials.RefreshExpiry.IsZero() && !now.Before(credentials.RefreshExpiry) {
		fmt.Fprintln(stderr, "login required")
		return false
	}

	if auth.NeedsRefresh(credentials, now, 5*time.Minute) {
		if credentials.RefreshToken == "" {
			fmt.Fprintln(stderr, "login required")
			return false
		}
		cfg, err := config.Load(configPath)
		if err != nil {
			fmt.Fprintln(stderr, "login required")
			return false
		}
		store := &auth.FileCredentialStore{Path: defaultCredentialsPath()}
		credentials, err = auth.RefreshAndSave(context.Background(), cfg, credentials, store)
		if err != nil || credentials.AccessToken == "" {
			fmt.Fprintln(stderr, "login required")
			return false
		}
		if auth.NeedsRefresh(credentials, time.Now(), 5*time.Minute) {
			fmt.Fprintln(stderr, "login required")
			return false
		}
	}
	return true
}

func newTask6APIClient(configPath, apiURL string) (*api.Client, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	if apiURL != "" {
		cfg, err = cfg.Override(config.Config{APIURL: apiURL})
		if err != nil {
			return nil, err
		}
	}
	credentials, err := auth.LoadCredentials(defaultCredentialsPath())
	if err != nil {
		return nil, err
	}
	provider := api.StaticTokenProvider(credentials.AccessToken)
	return api.NewClient(cfg.APIURL, &http.Client{Timeout: api.RequestTimeout}, provider), nil
}

func newPublicAPIClient(configPath, apiURL string) (*api.Client, error) {
	cfg, err := config.Load(configPath)
	if err != nil {
		if configPath != "" {
			return nil, err
		}

		for _, key := range []string{
			"PTM_API_URL", "PTM_ISSUER", "PTM_CLIENT_ID", "PTM_FORMAT",
			"PTM_BACKEND_IMAGE", "PTM_COMPOSE_FILE", "PTM_PROJECT",
			"PTM_AUTHORIZATION_ENDPOINT", "PTM_TOKEN_ENDPOINT", "PTM_REDIRECT_URI",
			"PTM_CALLBACK_PORT", "PTM_JWKS_URL", "PTM_AUDIENCE",
		} {
			if os.Getenv(key) != "" {
				return nil, err
			}
		}

		if home, homeErr := os.UserHomeDir(); homeErr == nil {
			defaultPath := filepath.Join(home, ".ptm", "config.yaml")
			if _, statErr := os.Stat(defaultPath); statErr == nil || !os.IsNotExist(statErr) {
				return nil, err
			}
		}
		cfg = config.Default()
	} else if apiURL != "" {
		cfg, err = cfg.Override(config.Config{APIURL: apiURL})
		if err != nil {
			return nil, err
		}
	}
	if apiURL != "" {
		cfg, err = cfg.Override(config.Config{APIURL: apiURL})
		if err != nil {
			return nil, err
		}
	}
	return api.NewClient(cfg.APIURL, &http.Client{Timeout: api.RequestTimeout}, api.StaticTokenProvider("")), nil
}
