// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	MaxJSONBytes    int64 = 4 * 1024 * 1024
	MaxTextBytes    int64 = 1024 * 1024
	MaxBackupBytes  int64 = 16 * 1024 * 1024
	MaxRestoreBytes int64 = 16 * 1024 * 1024
	RequestTimeout        = 30 * time.Second
)

// TokenProvider supplies a bearer access token and may refresh it before use.
// Implementations are responsible for persisting rotated credentials.
type TokenProvider interface {
	AccessToken(context.Context) (string, error)
}

// StaticTokenProvider is useful for one-shot API clients and tests.
type StaticTokenProvider string

func (p StaticTokenProvider) AccessToken(context.Context) (string, error) { return string(p), nil }

// Client is a bounded HTTP client for the PTM OpenAPI operations.
type Client struct {
	baseURL    string
	httpClient *http.Client
	provider   TokenProvider
}

func NewClient(baseURL string, HTTPClient *http.Client, TokenProvider TokenProvider) *Client {
	if HTTPClient == nil {
		HTTPClient = &http.Client{Timeout: RequestTimeout}
	} else if HTTPClient.Timeout <= 0 {
		clone := *HTTPClient
		clone.Timeout = RequestTimeout
		HTTPClient = &clone
	}
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), httpClient: HTTPClient, provider: TokenProvider}
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	if c.provider == nil {
		return "", nil
	}
	// TokenProvider is intentionally typed at the public boundary. This helper
	// also accepts common test/provider adapters without changing request semantics.
	token, err := c.provider.AccessToken(ctx)
	if err != nil {
		return "", err
	}
	return token, nil
}

func (c *Client) newRequest(ctx context.Context, method, path, operation string, body io.Reader, contentType string) (*http.Request, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, &HTTPError{StatusCode: 401, Message: "login required: unable to refresh credentials", Operation: operation}
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return req, nil
}

func (c *Client) do(req *http.Request, operation string) (*http.Response, error) {
	response, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		message, readErr := readLimitedText(response.Body, MaxTextBytes)
		response.Body.Close()
		if readErr != nil {
			message = ""
		}
		return nil, &HTTPError{StatusCode: response.StatusCode, Message: sanitizeHTTPErrorMessage(response.StatusCode, message), Operation: operation}
	}
	return response, nil
}

func readLimitedText(r io.Reader, limit int64) (string, error) {
	payload, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return "", err
	}
	if int64(len(payload)) > limit {
		return "", fmt.Errorf("response exceeds configured limit")
	}
	return string(payload), nil
}

func (c *Client) decodeJSON(req *http.Request, operation string, target any) (bool, error) {
	response, err := c.do(req, operation)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNoContent {
		return false, nil
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, MaxJSONBytes+1))
	if err != nil {
		return false, err
	}
	if int64(len(payload)) > MaxJSONBytes {
		return false, fmt.Errorf("JSON response exceeds configured limit")
	}
	if len(bytes.TrimSpace(payload)) == 0 {
		return false, nil
	}
	if err := json.Unmarshal(payload, target); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Client) ListActivities(ctx context.Context, includeHidden ...bool) (Activities, error) {
	path := "/activities"
	if len(includeHidden) > 0 && includeHidden[0] {
		path += "?hidden=true"
	}
	req, err := c.newRequest(ctx, http.MethodGet, path, "getActivities", nil, "")
	if err != nil {
		return nil, err
	}
	var result Activities
	_, err = c.decodeJSON(req, "getActivities", &result)
	return result, err
}

func (c *Client) GetActivities(ctx context.Context, includeHidden ...bool) (Activities, error) {
	return c.ListActivities(ctx, includeHidden...)
}

func (c *Client) GetActivity(ctx context.Context, id int64) (*Activity, error) {
	req, err := c.newRequest(ctx, http.MethodGet, fmt.Sprintf("/activities/%d", id), "getActivity", nil, "")
	if err != nil {
		return nil, err
	}
	var result Activity
	_, err = c.decodeJSON(req, "getActivity", &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) CreateActivity(ctx context.Context, data interface{}) (*Activity, error) {
	body, err := encodeJSON(data)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodPost, "/activities", "addActivity", bytes.NewReader(body), "application/json")
	if err != nil {
		return nil, err
	}
	var result Activity
	_, err = c.decodeJSON(req, "addActivity", &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) AddActivity(ctx context.Context, data interface{}) (*Activity, error) {
	return c.CreateActivity(ctx, data)
}

func (c *Client) ChangeActivity(ctx context.Context, id int64, data interface{}) (*Activity, error) {
	body, err := encodeJSON(data)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodPatch, fmt.Sprintf("/activities/%d", id), "changeActivity", bytes.NewReader(body), "application/json")
	if err != nil {
		return nil, err
	}
	var result Activity
	_, err = c.decodeJSON(req, "changeActivity", &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DeleteActivity(ctx context.Context, id int64) (bool, error) {
	req, err := c.newRequest(ctx, http.MethodDelete, fmt.Sprintf("/activities/%d", id), "deleteActivity", nil, "")
	if err != nil {
		return false, err
	}
	response, err := c.do(req, "deleteActivity")
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusNoContent, nil
}

func (c *Client) ListBookings(ctx context.Context, day string, until ...string) (Bookings, error) {
	values := url.Values{}
	values.Set("day", day)
	if len(until) > 0 && until[0] != "" {
		values.Set("until", until[0])
	}
	req, err := c.newRequest(ctx, http.MethodGet, "/bookings?"+values.Encode(), "getBookings", nil, "")
	if err != nil {
		return nil, err
	}
	var result Bookings
	_, err = c.decodeJSON(req, "getBookings", &result)
	return result, err
}

func (c *Client) GetBookings(ctx context.Context, day string, until ...string) (Bookings, error) {
	return c.ListBookings(ctx, day, until...)
}

func (c *Client) GetBooking(ctx context.Context, id int64) (*Booking, error) {
	req, err := c.newRequest(ctx, http.MethodGet, fmt.Sprintf("/bookings/%d", id), "getBooking", nil, "")
	if err != nil {
		return nil, err
	}
	var result Booking
	_, err = c.decodeJSON(req, "getBooking", &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) CreateBooking(ctx context.Context, data interface{}) (*Booking, error) {
	body, err := encodeJSON(data)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodPost, "/bookings", "addBooking", bytes.NewReader(body), "application/json")
	if err != nil {
		return nil, err
	}
	var result Booking
	_, err = c.decodeJSON(req, "addBooking", &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) AddBooking(ctx context.Context, data interface{}) (*Booking, error) {
	return c.CreateBooking(ctx, data)
}

func (c *Client) ChangeBooking(ctx context.Context, id int64, data interface{}) (*Booking, error) {
	body, err := encodeJSON(data)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodPatch, fmt.Sprintf("/bookings/%d", id), "changeBooking", bytes.NewReader(body), "application/json")
	if err != nil {
		return nil, err
	}
	var result Booking
	_, err = c.decodeJSON(req, "changeBooking", &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DeleteBooking(ctx context.Context, id int64) (bool, error) {
	req, err := c.newRequest(ctx, http.MethodDelete, fmt.Sprintf("/bookings/%d", id), "deleteBooking", nil, "")
	if err != nil {
		return false, err
	}
	response, err := c.do(req, "deleteBooking")
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	return response.StatusCode == http.StatusNoContent, nil
}

func (c *Client) AddBreak(ctx context.Context, data interface{}) (Bookings, error) {
	body, err := encodeJSON(data)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodPut, "/bookings", "addBreak", bytes.NewReader(body), "application/json")
	if err != nil {
		return nil, err
	}
	var result Bookings
	_, err = c.decodeJSON(req, "addBreak", &result)
	return result, err
}

func (c *Client) RunAnalysis(ctx context.Context, analyzer, startDate string, endDate ...string) (Analysis, error) {
	values := url.Values{}
	values.Set("startdate", startDate)
	if len(endDate) > 0 && endDate[0] != "" {
		values.Set("enddate", endDate[0])
	}
	path := "/analysis/" + url.PathEscape(analyzer) + "?" + values.Encode()
	req, err := c.newRequest(ctx, http.MethodGet, path, "runAnalysis", nil, "")
	if err != nil {
		return nil, err
	}
	var result Analysis
	content, err := c.decodeJSON(req, "runAnalysis", &result)
	if err != nil {
		return nil, err
	}
	if !content {
		return nil, nil
	}
	return result, nil
}

func (c *Client) GetAnalysis(ctx context.Context, analyzer, startDate string, endDate ...string) (Analysis, error) {
	return c.RunAnalysis(ctx, analyzer, startDate, endDate...)
}

func (c *Client) Backup(ctx context.Context) ([]byte, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/backup", "backup", nil, "")
	if err != nil {
		return nil, err
	}
	response, err := c.do(req, "backup")
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(response.Body, MaxBackupBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(payload)) > MaxBackupBytes {
		return nil, fmt.Errorf("backup ZIP exceeds configured limit")
	}
	if err := ValidateBackupZIP(payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func (c *Client) Restore(ctx context.Context, archive interface{}) error {
	var payload []byte
	var err error
	switch value := archive.(type) {
	case io.Reader:
		payload, err = io.ReadAll(io.LimitReader(value, MaxRestoreBytes+1))
		if err != nil {
			return err
		}
	case []byte:
		payload = value
	case string:
		payload = []byte(value)
	default:
		return fmt.Errorf("restore archive must be a reader or byte data")
	}
	if int64(len(payload)) > MaxRestoreBytes {
		return fmt.Errorf("restore ZIP exceeds configured limit")
	}
	if err := validateBackupZIP(payload, MaxRestoreBytes); err != nil {
		return err
	}
	req, err := c.newRequest(ctx, http.MethodPut, "/backup", "restore", bytes.NewReader(payload), "application/zip")
	if err != nil {
		return err
	}
	response, err := c.do(req, "restore")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		return &HTTPError{StatusCode: response.StatusCode, Message: "restore returned unexpected success status", Operation: "restore"}
	}
	return nil
}

func (c *Client) RestoreBackup(ctx context.Context, archive interface{}) error {
	return c.Restore(ctx, archive)
}

func (c *Client) License(ctx context.Context) (string, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/licenses", "license", nil, "")
	if err != nil {
		return "", err
	}
	response, err := c.do(req, "license")
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	payload, err := readLimitedText(response.Body, MaxTextBytes)
	return payload, err
}

func (c *Client) Licenses(ctx context.Context) (string, error) {
	return c.License(ctx)
}

func encodeJSON(value interface{}) ([]byte, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if int64(len(payload)) > MaxJSONBytes {
		return nil, fmt.Errorf("JSON request exceeds configured limit")
	}
	return payload, nil
}

// ValidateBackupZIP validates a downloaded backup ZIP locally before it is written.
func ValidateBackupZIP(payload []byte) error {
	return validateBackupZIP(payload, MaxBackupBytes)
}

// ValidateRestoreArchive validates a restore ZIP locally before it is uploaded.
func ValidateRestoreArchive(payload []byte) error {
	return validateBackupZIP(payload, MaxRestoreBytes)
}

// ValidateBackupJSON validates the full restore JSON document independently of a ZIP archive.
func ValidateBackupJSON(payload []byte) error {
	if int64(len(payload)) > MaxBackupBytes {
		return fmt.Errorf("backup.json exceeds configured limit")
	}
	if err := rejectDuplicateJSONKeys(payload); err != nil {
		return err
	}

	type backupActivity struct {
		ID           *int64  `json:"id"`
		ProjectName  *string `json:"projectName"`
		ActivityName *string `json:"activityName"`
		ProjectID    *string `json:"projectId"`
		ActivityID   *string `json:"activityId"`
		Hidden       *bool   `json:"hidden"`
	}
	type backupBooking struct {
		ID         *int64  `json:"id"`
		Bookingday *string `json:"bookingday"`
		Starttime  *string `json:"starttime"`
		Endtime    *string `json:"endtime,omitempty"`
		Activity   *int64  `json:"activity"`
		Comment    *string `json:"comment,omitempty"`
	}
	type backupDocument struct {
		Version    *int             `json:"version"`
		Activities []backupActivity `json:"activities"`
		Bookings   []backupBooking  `json:"bookings"`
	}

	var document backupDocument
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&document); err != nil {
		return fmt.Errorf("invalid backup.json: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("invalid backup.json: trailing data")
	}
	if document.Version == nil || *document.Version != 1 {
		return fmt.Errorf("invalid backup.json: version must be 1")
	}
	if document.Activities == nil {
		return fmt.Errorf("invalid backup.json: activities must be a JSON array")
	}
	if document.Bookings == nil {
		return fmt.Errorf("invalid backup.json: bookings must be a JSON array")
	}

	activityIDs := make(map[int64]struct{}, len(document.Activities))
	for i, activity := range document.Activities {
		if activity.ID == nil || activity.ProjectName == nil || activity.ActivityName == nil || activity.ProjectID == nil || activity.ActivityID == nil || activity.Hidden == nil {
			return fmt.Errorf("invalid backup.json activity element %d: missing required fields", i)
		}
		if _, exists := activityIDs[*activity.ID]; exists {
			return fmt.Errorf("invalid backup.json activity element %d: duplicate id %d", i, *activity.ID)
		}
		activityIDs[*activity.ID] = struct{}{}
	}

	bookingIDs := make(map[int64]struct{}, len(document.Bookings))
	for i, booking := range document.Bookings {
		if booking.ID == nil || booking.Bookingday == nil || booking.Starttime == nil || booking.Activity == nil {
			return fmt.Errorf("invalid backup.json booking element %d: missing required fields", i)
		}
		if _, exists := bookingIDs[*booking.ID]; exists {
			return fmt.Errorf("invalid backup.json booking element %d: duplicate id %d", i, *booking.ID)
		}
		bookingIDs[*booking.ID] = struct{}{}
		if _, ok := activityIDs[*booking.Activity]; !ok {
			return fmt.Errorf("invalid backup.json booking element %d: activity reference %d not found", i, *booking.Activity)
		}
		parsedDay, err := time.Parse("2006-01-02", *booking.Bookingday)
		if err != nil || parsedDay.Format("2006-01-02") != *booking.Bookingday {
			return fmt.Errorf("invalid backup.json booking element %d: invalid booking date", i)
		}
		if !validBackupTime(*booking.Starttime, false) {
			return fmt.Errorf("invalid backup.json booking element %d: invalid start time", i)
		}
		if booking.Endtime != nil && !validBackupTime(*booking.Endtime, true) {
			return fmt.Errorf("invalid backup.json booking element %d: invalid end time", i)
		}
	}
	return nil
}

func rejectDuplicateJSONKeys(payload []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber()

	var walk func() error
	walk = func() error {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch delim := token.(type) {
		case json.Delim:
			if delim == '{' {
				seen := make(map[string]struct{})
				for decoder.More() {
					keyToken, err := decoder.Token()
					if err != nil {
						return err
					}
					key, ok := keyToken.(string)
					if !ok {
						return fmt.Errorf("invalid backup.json: object key is not a string")
					}
					if _, exists := seen[key]; exists {
						return fmt.Errorf("invalid backup.json: duplicate key %q", key)
					}
					seen[key] = struct{}{}
					if err := walk(); err != nil {
						return err
					}
				}
				if _, err := decoder.Token(); err != nil {
					return err
				}
			} else if delim == '[' {
				for decoder.More() {
					if err := walk(); err != nil {
						return err
					}
				}
				if _, err := decoder.Token(); err != nil {
					return err
				}
			}
		}
		return nil
	}

	if err := walk(); err != nil {
		return fmt.Errorf("invalid backup.json: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("invalid backup.json: trailing data")
	}
	return nil
}

func validBackupTime(value string, end bool) bool {
	if len(value) != 5 || value[2] != ':' {
		return false
	}
	for i, ch := range value {
		if i == 2 {
			continue
		}
		if ch < '0' || ch > '9' {
			return false
		}
	}
	hours := int(value[0]-'0')*10 + int(value[1]-'0')
	minutes := int(value[3]-'0')*10 + int(value[4]-'0')
	if minutes > 59 || hours > 24 {
		return false
	}
	return hours < 24 || (end && minutes == 0)
}

func validateBackupZIP(payload []byte, limit int64) error {
	if int64(len(payload)) > limit {
		return fmt.Errorf("backup ZIP exceeds configured limit")
	}
	reader, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return fmt.Errorf("invalid backup ZIP: %w", err)
	}
	if len(reader.File) != 1 {
		return fmt.Errorf("backup ZIP must contain exactly one backup.json entry")
	}
	entry := reader.File[0]
	if entry.Name != "backup.json" || !entry.Mode().IsRegular() {
		return fmt.Errorf("backup ZIP must contain exactly one regular backup.json entry")
	}
	if entry.UncompressedSize64 > uint64(limit) {
		return fmt.Errorf("backup.json exceeds configured limit")
	}
	file, err := entry.Open()
	if err != nil {
		return fmt.Errorf("unable to read backup.json: %w", err)
	}
	data, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	closeErr := file.Close()
	if readErr != nil {
		return fmt.Errorf("unable to read backup.json: %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("unable to close backup.json: %w", closeErr)
	}
	if int64(len(data)) > limit {
		return fmt.Errorf("backup.json exceeds configured limit")
	}
	return ValidateBackupJSON(data)
}
