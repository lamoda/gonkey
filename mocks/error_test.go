package mocks_test

import (
	"errors"
	"testing"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/internal/testutils"
	"github.com/lamoda/gonkey/v2/mocks"
)

func TestError_Unwrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		innerErr       error
		serviceName    string
		wantCategory   gonkey.ErrorCategory
		wantIdentifier string
	}{
		{
			name:           "unwrap gonkey.CheckError with service name",
			innerErr:       &gonkey.CheckError{Category: gonkey.ErrorCategoryMock, Identifier: "test-service", Message: "test error"},
			serviceName:    "test-service",
			wantCategory:   gonkey.ErrorCategoryMock,
			wantIdentifier: "test-service",
		},
		{
			name:           "unwrap gonkey.CheckError without service name",
			innerErr:       &gonkey.CheckError{Category: gonkey.ErrorCategoryMock, Message: "test error without service"},
			serviceName:    "wrapper-service",
			wantCategory:   gonkey.ErrorCategoryMock,
			wantIdentifier: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			wrappedErr := mocks.WrapError(tt.innerErr, tt.serviceName)

			var checkErr *gonkey.CheckError
			testutils.Require(t).True(errors.As(wrappedErr, &checkErr), "errors.As should extract gonkey.CheckError from mocks.Error")

			testutils.Assert(t).Equal(tt.wantCategory, checkErr.Category)
			testutils.Assert(t).Equal(tt.wantIdentifier, checkErr.Identifier)
		})
	}
}

func TestRequestConstraintError_Unwrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		innerErr       error
		wantCategory   gonkey.ErrorCategory
		wantIdentifier string
	}{
		{
			name:           "unwrap gonkey.CheckError with service name",
			innerErr:       &gonkey.CheckError{Category: gonkey.ErrorCategoryMock, Identifier: "test-service", Message: "constraint failed"},
			wantCategory:   gonkey.ErrorCategoryMock,
			wantIdentifier: "test-service",
		},
		{
			name:           "unwrap gonkey.CheckError without service name",
			innerErr:       &gonkey.CheckError{Category: gonkey.ErrorCategoryMock, Message: "constraint failed"},
			wantCategory:   gonkey.ErrorCategoryMock,
			wantIdentifier: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			wrappedErr := mocks.WrapConstraint(tt.innerErr)

			var checkErr *gonkey.CheckError
			testutils.Require(t).True(errors.As(wrappedErr, &checkErr), "errors.As should extract gonkey.CheckError from RequestConstraintError")

			testutils.Assert(t).Equal(tt.wantCategory, checkErr.Category)
			testutils.Assert(t).Equal(tt.wantIdentifier, checkErr.Identifier)
		})
	}
}

func TestError_UnwrapChain(t *testing.T) {
	t.Parallel()

	var checkErr error = &gonkey.CheckError{Category: gonkey.ErrorCategoryMock, Identifier: "my-service", Message: "deep error"}

	mocksErr := mocks.WrapError(checkErr, "my-service")

	constraintErr := mocks.WrapConstraint(mocksErr)

	var extractedErr *gonkey.CheckError
	testutils.Require(t).True(errors.As(constraintErr, &extractedErr), "errors.As should extract gonkey.CheckError from deeply wrapped error")

	testutils.Assert(t).Equal(gonkey.ErrorCategoryMock, extractedErr.Category)
	testutils.Assert(t).Equal("my-service", extractedErr.Identifier)
}
