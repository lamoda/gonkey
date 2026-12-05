package mocks

import (
	"errors"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"

	"github.com/lamoda/gonkey/v2/models"
)

func TestError_Unwrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		innerErr       error
		serviceName    string
		wantCategory   models.ErrorCategory
		wantIdentifier string
	}{
		{
			name:           "unwrap CheckError with service name",
			innerErr:       models.NewMockErrorWithService("test-service", "test error"),
			serviceName:    "test-service",
			wantCategory:   models.ErrorCategoryMock,
			wantIdentifier: "test-service",
		},
		{
			name:           "unwrap CheckError without service name",
			innerErr:       models.NewMockError("test error without service"),
			serviceName:    "wrapper-service",
			wantCategory:   models.ErrorCategoryMock,
			wantIdentifier: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			wrappedErr := &Error{
				error:       tt.innerErr,
				ServiceName: tt.serviceName,
			}

			var checkErr *models.CheckError
			testutils.Require(t).True(errors.As(wrappedErr, &checkErr), "errors.As should extract CheckError from mocks.Error")

			testutils.Assert(t).Equal(tt.wantCategory, checkErr.GetCategory())
			testutils.Assert(t).Equal(tt.wantIdentifier, checkErr.GetIdentifier())
		})
	}
}

func TestRequestConstraintError_Unwrap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		innerErr       error
		wantCategory   models.ErrorCategory
		wantIdentifier string
	}{
		{
			name:           "unwrap CheckError with service name",
			innerErr:       models.NewMockErrorWithService("test-service", "constraint failed"),
			wantCategory:   models.ErrorCategoryMock,
			wantIdentifier: "test-service",
		},
		{
			name:           "unwrap CheckError without service name",
			innerErr:       models.NewMockError("constraint failed"),
			wantCategory:   models.ErrorCategoryMock,
			wantIdentifier: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			wrappedErr := &RequestConstraintError{
				error: tt.innerErr,
			}

			var checkErr *models.CheckError
			testutils.Require(t).True(errors.As(wrappedErr, &checkErr), "errors.As should extract CheckError from RequestConstraintError")

			testutils.Assert(t).Equal(tt.wantCategory, checkErr.GetCategory())
			testutils.Assert(t).Equal(tt.wantIdentifier, checkErr.GetIdentifier())
		})
	}
}

func TestError_UnwrapChain(t *testing.T) {
	t.Parallel()

	checkErr := models.NewMockErrorWithService("my-service", "deep error")

	mocksErr := &Error{
		error:       checkErr,
		ServiceName: "my-service",
	}

	constraintErr := &RequestConstraintError{
		error: mocksErr,
	}

	var extractedErr *models.CheckError
	testutils.Require(t).True(errors.As(constraintErr, &extractedErr), "errors.As should extract CheckError from deeply wrapped error")

	testutils.Assert(t).Equal(models.ErrorCategoryMock, extractedErr.GetCategory())
	testutils.Assert(t).Equal("my-service", extractedErr.GetIdentifier())
}
