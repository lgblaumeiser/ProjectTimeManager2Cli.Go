// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package api

import "errors"

// HTTPError represents a non-success HTTP response without exposing headers or credentials.
type HTTPError struct {
	StatusCode int
	Message    string
	Operation  string
}

func (e *HTTPError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return httpStatusText(e.StatusCode)
	}
	return e.Message
}

// AsHTTPError provides a small errors.As helper for typed response handling.
func AsHTTPError(err error, target **HTTPError) bool {
	if target == nil {
		return false
	}
	return errors.As(err, target)
}

func httpStatusText(status int) string {
	switch status {
	case 400:
		return "400 Bad Request"
	case 401:
		return "401 Unauthorized"
	case 403:
		return "403 Forbidden"
	case 404:
		return "404 Not Found"
	case 500:
		return "500 Internal Server Error"
	default:
		if status == 0 {
			return "HTTP request failed"
		}
		return httpStatusTextFallback(status)
	}
}

func httpStatusTextFallback(status int) string {
	return "HTTP status " + itoa(status)
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for value > 0 {
		i--
		buf[i] = byte('0' + value%10)
		value /= 10
	}
	return string(buf[i:])
}
