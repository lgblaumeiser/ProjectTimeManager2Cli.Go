// SPDX-FileCopyrightText: 2026 Project Time Manager contributors
// SPDX-License-Identifier: MIT

package api

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxHTTPErrorMessageBytes = 1024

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

// sanitizeMessage removes or encodes characters that are not allowed in HTTP response messages.
func sanitizeMessage(msg string) string {
	// Replace invalid control characters with a space.
	var b strings.Builder
	for _, r := range msg {
		if r < 32 || r > 126 {
			b.WriteRune(' ')
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// sanitizeUTF8 ensures the string is valid UTF-8, replacing invalid sequences with the Unicode replacement character.
func sanitizeUTF8(s string) string {
	if !utf8.ValidString(s) {
		return string(replaceInvalidUTF8([]byte(s)))
	}
	return s
}

// replaceInvalidUTF8 replaces invalid UTF-8 sequences in the byte slice with the Unicode replacement character.
func replaceInvalidUTF8(b []byte) []byte {
	valid := make([]byte, 0, len(b))
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r == utf8.RuneError && size == 1 {
			// Invalid UTF-8 sequence, replace with replacement character.
			valid = append(valid, 0xEF, 0xBF, 0xBD)
			b = b[1:]
		} else {
			valid = append(valid, b[:size]...)
			b = b[size:]
		}
	}
	return valid
}

// sanitizeHTTPErrorMessage trims, controls, and bounds the HTTP error message.
func sanitizeHTTPErrorMessage(status int, raw string) string {
	message := strings.TrimSpace(raw)
	if message == "" {
		return httpStatusText(status)
	}

	var builder strings.Builder
	builder.Grow(len(message))
	for _, r := range message {
		if r == '\r' || r == '\n' || unicode.IsControl(r) {
			return httpStatusText(status)
		}
		if builder.Len()+utf8.RuneLen(r) > maxHTTPErrorMessageBytes {
			break
		}
		builder.WriteRune(r)
	}
	message = strings.TrimSpace(builder.String())
	if message == "" {
		return httpStatusText(status)
	}

	if containsSensitiveHTTPErrorPattern(message) {
		return httpStatusText(status)
	}
	return message
}

// SanitizeHTTPError sanitizes the HTTPError fields to ensure they are safe for logging or display.
func SanitizeHTTPError(err *HTTPError) {
	if err == nil {
		return
	}
	if containsSensitiveHTTPErrorPattern(err.Message) || containsControlCharacter(err.Message) {
		err.Message = httpStatusText(err.StatusCode)
	} else {
		err.Message = truncateUTF8Bytes(sanitizeUTF8(sanitizeMessage(err.Message)), maxHTTPErrorMessageBytes)
	}
	if err.Message == "" {
		err.Message = httpStatusText(err.StatusCode)
	}
	if containsSensitiveHTTPErrorPattern(err.Operation) || containsControlCharacter(err.Operation) {
		err.Operation = ""
	} else {
		err.Operation = truncateUTF8Bytes(sanitizeUTF8(sanitizeMessage(err.Operation)), maxHTTPErrorMessageBytes)
	}
}

func truncateUTF8Bytes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	s = s[:limit]
	for !utf8.ValidString(s) && len(s) > 0 {
		s = s[:len(s)-1]
	}
	return strings.TrimSpace(s)
}

// containsSensitiveHTTPErrorPattern reports credential-related text that must not cross API boundaries.
func containsSensitiveHTTPErrorPattern(s string) bool {
	lower := strings.ToLower(s)
	for _, sensitive := range []string{
		"bearer", "authorization", "cookie", "token", "jwt", "secret",
		"password", "api_key", "apikey", "private_key", "credentials",
		"client_secret", "access_token", "refresh_token",
	} {
		if strings.Contains(lower, sensitive) {
			return true
		}
	}
	return false
}

func containsControlCharacter(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return true
		}
	}
	return false
}
