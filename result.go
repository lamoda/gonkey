package gonkey

import (
	"errors"
	"net/http"
	"strings"
)

// Output receives each completed scenario after its checks.
type Output interface {
	Process(*Result) error
}

// Summary counts scenario outcomes. Only failed assertions make Success false.
type Summary struct {
	Success bool
	Failed  int
	Skipped int
	Broken  int
	Total   int
}

type DatabaseResult struct {
	Query    string
	Response []string
}

// Result of test execution.
type Result struct {
	AssertionSummaries  []string // Successful asynchronous assertions in execution order.
	Path                string
	Query               string
	RequestMethod       string
	RequestHeaders      http.Header
	RequestCookies      []*http.Cookie
	RequestBody         string
	ResponseStatusCode  int
	ResponseStatus      string
	ResponseContentType string
	ResponseBody        string
	ResponseHeaders     map[string][]string
	Errors              []error
	Test                *Test
	DatabaseResult      []DatabaseResult
}

// Passed returns true if test passed (false otherwise).
func (r *Result) Passed() bool {
	return len(r.Errors) == 0
}

func (r *Result) allureStatus() (string, error) {
	if status := r.Test.Status; status == statusBroken || status == statusSkipped {
		return status, nil
	}
	if r.Passed() {
		return "passed", nil
	}
	var text strings.Builder
	var previous ErrorCategory
	for _, err := range r.Errors {
		var category ErrorCategory
		if checkErr, ok := errors.AsType[*CheckError](err); ok {
			category = checkErr.Category
		}
		if previous != "" && category != previous {
			text.WriteByte('\n')
		}
		text.WriteString(err.Error())
		text.WriteByte('\n')
		previous = category
	}

	return "failed", errors.New(text.String())
}

func (s *Summary) handleTest(test *Test, execute testExecutor) error {
	result, err := execute(test)
	switch {
	case errors.Is(err, errTestSkipped):
		s.Skipped++
	case errors.Is(err, errTestBroken):
		s.Broken++
	case err != nil:
		return err
	}
	s.Total++
	if result != nil && !result.Passed() {
		s.Failed++
	}
	s.Success = s.Failed == 0

	return nil
}
