package gonkey

import (
	"errors"
)

type summaryHandler struct {
	totalTests   int
	failedTests  int
	skippedTests int
	brokenTests  int
}

func newSummaryHandler() *summaryHandler {
	return &summaryHandler{}
}

func (h *summaryHandler) HandleTest(test *Test, executeTest testExecutor) error {
	testResult, err := executeTest(test)
	switch {
	case err != nil && errors.Is(err, errTestSkipped):
		h.skippedTests++
	case err != nil && errors.Is(err, errTestBroken):
		h.brokenTests++
	case err != nil:
		return err
	}

	h.totalTests++
	if testResult != nil && !testResult.Passed() {
		h.failedTests++
	}

	return nil
}

func (h *summaryHandler) Summary() *Summary {
	return &Summary{
		Success: h.failedTests == 0,
		Skipped: h.skippedTests,
		Broken:  h.brokenTests,
		Failed:  h.failedTests,
		Total:   h.totalTests,
	}
}
