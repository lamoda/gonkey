package gonkey

import (
	"errors"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func TestConsoleHandler_HandleTest_Summary(t *testing.T) {
	type result struct {
		result *Result
		err    error
	}
	tests := []struct {
		name            string
		testExecResults []result
		wantErr         bool
		expectedSummary *Summary
	}{
		{
			name:            "1 successful test",
			testExecResults: []result{{result: &Result{Errors: nil}}},
			expectedSummary: &Summary{
				Success: true,
				Failed:  0,
				Total:   1,
			},
		},
		{
			name: "1 successful test, 1 broken test",
			testExecResults: []result{
				{result: &Result{}, err: nil},
				{result: &Result{}, err: errTestBroken},
			},
			expectedSummary: &Summary{
				Success: true,
				Failed:  0,
				Broken:  1,
				Total:   2,
			},
		},
		{
			name: "1 successful test, 1 skipped test",
			testExecResults: []result{
				{result: &Result{}, err: nil},
				{result: &Result{}, err: errTestSkipped},
			},
			expectedSummary: &Summary{
				Success: true,
				Skipped: 1,
				Total:   2,
			},
		},
		{
			name: "1 successful test, 1 failed test",
			testExecResults: []result{
				{result: &Result{}, err: nil},
				{result: &Result{Errors: []error{errors.New("some err")}}, err: nil},
			},
			expectedSummary: &Summary{
				Success: false,
				Failed:  1,
				Total:   2,
			},
		},
		{
			name: "test with unexpected error",
			testExecResults: []result{
				{result: &Result{}, err: errors.New("unexpected error")},
			},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary := &Summary{Success: true}

			for _, execResult := range tt.testExecResults {
				executor := func(*Test) (*Result, error) {
					return execResult.result, execResult.err
				}
				err := summary.handleTest(nil, executor)
				if tt.wantErr {
					testutils.Require(t).Error(err)

					return
				}

				testutils.Require(t).NoError(err)
			}

			testutils.Require(t).Equal(tt.expectedSummary, summary)
		})
	}
}
