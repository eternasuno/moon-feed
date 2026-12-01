// Package apperr defines errors that the HTTP layer maps to API responses.
package apperr

import (
	"errors"
	"net/http"
)

// Codes understood by the frontend; the UI translates by code.
const (
	CodeValidation   = "validation"
	CodeNotFound     = "not_found"
	CodeUpstream     = "upstream"
	CodeScript       = "script"
	CodeUnauthorized = "unauthorized"
	CodeRateLimited  = "rate_limited"
	CodeForbidden    = "forbidden"
	CodeInternal     = "internal"
)

// Error is an error with a stable code, an English message and an optional
// form field.
type Error struct {
	Code    string
	Message string
	Field   string
}

func (e *Error) Error() string {
	if e.Field != "" {
		return e.Field + ": " + e.Message
	}

	return e.Message
}

// ErrNotFound reports a missing feed.
var ErrNotFound = &Error{Code: CodeNotFound, Message: "not found"}

// Validation returns a validation error for field.
func Validation(field, message string) *Error {
	return &Error{Code: CodeValidation, Message: message, Field: field}
}

// Upstream returns an error describing a failed source read.
func Upstream(message string) *Error {
	return &Error{Code: CodeUpstream, Message: message}
}

// Script returns an error describing an invalid script.
func Script(message string) *Error {
	return &Error{Code: CodeScript, Message: message, Field: "code"}
}

// Status returns the HTTP status for err.
func Status(err error) int {
	var appErr *Error
	if !errors.As(err, &appErr) {
		return http.StatusInternalServerError
	}

	switch appErr.Code {
	case CodeNotFound:
		return http.StatusNotFound
	case CodeUnauthorized:
		return http.StatusUnauthorized
	case CodeRateLimited:
		return http.StatusTooManyRequests
	case CodeForbidden:
		return http.StatusForbidden
	case CodeInternal:
		return http.StatusInternalServerError
	default:
		return http.StatusUnprocessableEntity
	}
}
