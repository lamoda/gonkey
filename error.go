package gonkey

import (
	"fmt"
	"strconv"
)

// ErrorCategory defines the type of check that failed.
type ErrorCategory string

const (
	ErrorCategoryStatusCode     ErrorCategory = "status_code"
	ErrorCategoryResponseBody   ErrorCategory = "body"
	ErrorCategoryResponseHeader ErrorCategory = "header"
	ErrorCategoryDatabase       ErrorCategory = "database"
	ErrorCategoryMock           ErrorCategory = "mock"
)

// CheckError represents a typed error from a specific check.
type CheckError struct {
	Category   ErrorCategory
	Identifier string
	Message    string
	Err        error
}

func (e *CheckError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s", e.Message, e.Err.Error())
	}

	return e.Message
}

func (e *CheckError) Unwrap() error {
	return e.Err
}

func newStatusCodeError(expected, actual int) error {
	return &CheckError{
		Category: ErrorCategoryStatusCode,
		Message:  fmt.Sprintf("status code mismatch: expected %d, got %d", expected, actual),
	}
}

func newBodyError(msg string, args ...any) error {
	return &CheckError{
		Category: ErrorCategoryResponseBody,
		Message:  fmt.Sprintf(msg, args...),
	}
}

func newBodyErrorWithCause(err error, msg string, args ...any) error {
	return &CheckError{
		Category: ErrorCategoryResponseBody,
		Message:  fmt.Sprintf(msg, args...),
		Err:      err,
	}
}

func newHeaderError(msg string, args ...any) error {
	return &CheckError{
		Category: ErrorCategoryResponseHeader,
		Message:  fmt.Sprintf(msg, args...),
	}
}

func newDatabaseError(msg string, args ...any) error {
	return &CheckError{
		Category: ErrorCategoryDatabase,
		Message:  fmt.Sprintf(msg, args...),
	}
}

func newDatabaseErrorWithCause(err error, msg string, args ...any) error {
	return &CheckError{
		Category: ErrorCategoryDatabase,
		Message:  fmt.Sprintf(msg, args...),
		Err:      err,
	}
}

func newDatabaseErrorWithIdentifier(queryIndex int, msg string, args ...any) error {
	return &CheckError{
		Category:   ErrorCategoryDatabase,
		Identifier: strconv.Itoa(queryIndex),
		Message:    fmt.Sprintf(msg, args...),
	}
}
