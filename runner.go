package gonkey

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lamoda/gonkey/v2/internal/report"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/variables"
)

// VariableFunction generates a string value for a test variable.
type VariableFunction = variables.Function

type runnerConfig struct {
	Context context.Context

	Host              string
	Mocks             *mocks.Mocks
	MocksLoader       *mocks.Loader
	Variables         *variableSet
	VariableFunctions map[string]VariableFunction
	HTTPProxyURL      *url.URL
}

type (
	testExecutor func(*Test) (*Result, error)
	testHandler  func(*Test, testExecutor) error
)

type scenarioRunner struct {
	html                 *HTMLReportOptions
	trace                *report.Trace
	item                 *report.Case
	loader               *yamlLoader
	testExecutionHandler testHandler
	output               []Output
	checkers             []Checker
	client               *http.Client
	storages             storageRegistry

	config *runnerConfig
}

func newRunner(config *runnerConfig, loader *yamlLoader, handler testHandler) *scenarioRunner {
	return &scenarioRunner{
		config:               config,
		loader:               loader,
		testExecutionHandler: handler,
		client:               newClient(config.HTTPProxyURL),
	}
}

func (r *scenarioRunner) AddOutput(o ...Output) {
	r.output = append(r.output, o...)
}

func (r *scenarioRunner) AddCheckers(c ...Checker) {
	r.checkers = append(r.checkers, c...)
}

func (r *scenarioRunner) Run() (runErr error) {
	var site *report.Site
	if r.html != nil {
		site = r.plan()
		defer func() {
			site.Partial = runErr != nil
			for i, c := range site.Cases {
				if c.Status == report.Unknown {
					site.Partial = true
					site.Write(i, report.Detail{})
				}
			}
			if err := site.Close(); err != nil {
				runErr = errors.Join(runErr, fmt.Errorf("HTML report: %w", err))
			}
		}()
	}
	tests, err := r.loader.Load()
	if err != nil {
		return err
	}

	// A file can chain requests through declarations, mock captures and
	// variables_to_set. Independent files start from the configured seed.
	seed := newVariables()
	if r.config.Variables != nil {
		seed.Merge(r.config.Variables)
	}
	chains := map[string]*variableSet{}
	var mu sync.Mutex
	hasFocused := checkHasFocused(tests)
	for index, loadedTest := range tests {
		test := *loadedTest
		if hasFocused {
			switch test.Status {
			case "focus":
				test.Status = ""
			case statusBroken:
				// do nothing
			default:
				test.Status = statusSkipped
			}
		}

		execute := func(test *Test) (res *Result, execErr error) {
			r := r
			if site != nil {
				copyRunner := *r
				r = &copyRunner
				r.item = site.Cases[index]
				r.trace = &report.Trace{}
				r.storages.trace = r.trace
				start := time.Now()
				defer func() {
					mu.Lock()
					defer mu.Unlock()
					r.record(site, index, start, res, execErr)
				}()
			}
			switch test.Status {
			case statusBroken:
				return nil, errTestBroken
			case statusSkipped:
				return nil, errTestSkipped
			}
			mu.Lock()
			chain := chains[test.Filename]
			if chain == nil || test.Filename == "" {
				chain = newVariables()
				chain.Merge(seed)
				chains[test.Filename] = chain
			}
			local := newVariables()
			local.Merge(chain)
			mu.Unlock()
			testResult, err := r.executeTest(test, local)
			mu.Lock()
			chain.Merge(local)
			if r.config.Variables != nil {
				r.config.Variables.Merge(local)
			}
			mu.Unlock()
			if err != nil {
				return nil, err
			}

			for _, o := range r.output {
				if err := o.Process(testResult); err != nil {
					return nil, err
				}
			}

			return testResult, nil
		}
		err := r.testExecutionHandler(&test, execute)
		if err != nil {
			return fmt.Errorf("test %s error: %w", test.Name, err)
		}
	}

	return nil
}

var (
	errTestSkipped = errors.New("test was skipped")
	errTestBroken  = errors.New("test was broken")
)

// Custom loaders can supply Test directly, bypassing YAML validation.
func (r *scenarioRunner) validateAssertions(test *Test) error {
	for _, db := range test.AllDatabaseChecks() {
		if db.Eventually == nil {
			continue
		}
		if test.Retry.Count > 0 {
			return errors.New("retry and eventually cannot be combined")
		}
		if db.Eventually.Interval <= 0 || db.Eventually.Timeout < db.Eventually.Interval ||
			strings.TrimSpace(db.Query) == "" || db.Response == nil {
			return fmt.Errorf("invalid eventually database check for %q", db.Name)
		}
	}
	for service, raw := range test.MocksDefinition {
		active, err := mocks.HasCallPolicy(raw)
		if err != nil {
			return fmt.Errorf("mock %q: %w", service, err)
		}
		if !active {
			continue
		}
		if test.Retry.Count > 0 {
			return errors.New("retry and eventually cannot be combined")
		}
		if r.config.Mocks == nil || r.config.Mocks.Service(service) == nil || r.config.MocksLoader == nil {
			return fmt.Errorf("eventually requires a configured mock service %q", service)
		}
	}

	return nil
}

func (r *scenarioRunner) executeTest(v *Test, vars *variableSet) (*Result, error) {
	if err := r.validateAssertions(v); err != nil {
		return nil, err
	}
	testVariables, err := r.resolveTestVariables(v.CombinedVariables)
	if err != nil {
		return nil, err
	}
	// Existing scenarios share declarations and response captures. Fixture
	// exports only enter the local copy used to prepare this request.
	vars.Load(testVariables)
	local := newVariables()
	local.Functions = r.config.VariableFunctions
	local.Merge(vars)
	for name, value := range v.TypedVariables {
		if _, str := value.(string); !str {
			local.SetValue(name, value)
		}
	}
	if err := r.storages.loadWithVariables(v, local.Variables); err != nil {
		return nil, err
	}
	v = local.Apply(v)

	if r.trace != nil && r.config.Mocks != nil {
		defer r.config.Mocks.Observe(r.trace)()
	}
	// reset mocks
	if r.config.Mocks != nil {
		// prevent deriving the definition from previous test
		r.config.Mocks.ResetDefinitions()
		r.config.Mocks.ResetRunningContext()
	}

	// Load definitions and settings together, including settings-only tests.
	if r.config.MocksLoader != nil && (v.MocksDefinition != nil || v.MockSettingsDefinition != nil) {
		i := r.trace.Start(report.Client, "Configure mocks")
		err := r.config.MocksLoader.LoadWithSettings(v.MocksDefinition, v.MockSettingsDefinition)
		r.trace.Finish(i, err != nil)
		if err != nil {
			return nil, err
		}
	}

	// launch script in cmd interface
	if v.BeforeScript != "" {
		i := r.trace.Start(report.Client, "BeforeScript · "+filepath.Base(v.BeforeScript))
		err := runCommand(v.BeforeScript, v.BeforeScriptTimeout)
		r.trace.Finish(i, err != nil)
		if err != nil {
			return nil, err
		}
	}

	// make pause
	pause := v.Pause
	if pause > 0 {
		time.Sleep(time.Duration(pause) * time.Second)
		fmt.Printf("Sleep %ds before requests\n", pause)
	}

	if v.Retry.Count <= 0 {
		return r.executeAttempt(v, testVariables, vars)
	}

	for retriesLeft := v.Retry.Count; ; retriesLeft-- {
		attemptVariables := newVariables()
		attemptVariables.Merge(vars)

		result, err := r.executeAttempt(v, testVariables, attemptVariables)
		if err != nil {
			return nil, err
		}
		if result.Passed() || retriesLeft == 0 {
			vars.Merge(attemptVariables)
			return result, nil
		}

		time.Sleep(v.Retry.Frequency)
		if r.config.Mocks != nil {
			r.config.Mocks.ResetRunningContext()
		}
	}
}

func (r *scenarioRunner) executeAttempt(v *Test, testVariables map[string]string, vars *variableSet) (*Result, error) {
	req, err := newRequest(r.config.Host, v)
	if err != nil {
		return nil, err
	}

	attempts := make([]StorageAttempt, 0, len(v.PreparedChecks))
	defer func() {
		for _, attempt := range slices.Backward(attempts) {
			attempt.Close()
		}
	}()
	for _, check := range v.PreparedChecks {
		storage, _, _ := r.storages.lookup(check.Name)
		adapter := storage.Preparer
		if adapter == nil {
			return nil, fmt.Errorf("dbChecks: storage %q has no adapter for options", check.Name)
		}
		i := r.trace.Start(r.storages.participant(check.Name), "Prepare")
		attempt, err := adapter.Prepare(check.Options)
		r.trace.Finish(i, err != nil)
		if err != nil {
			return nil, fmt.Errorf("prepare storage %q: %w", check.Name, err)
		}
		attempts = append(attempts, attempt)
	}

	if r.config.Context != nil {
		req = req.WithContext(r.config.Context)
	}
	var request int
	if r.trace != nil {
		r.item.Method = req.Method
		r.item.Path = req.URL.EscapedPath()
		event := report.Event{From: report.Client, To: report.Service, Label: req.Method + " " + r.item.Path}
		if r.html.IncludePayloads {
			event.Detail = r.payload(actualRequestBody(req))
		}
		request = r.trace.Add(event)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		r.trace.Reply(request, "HTTP transport error", "", report.Failed)

		return nil, err
	}

	body, err := io.ReadAll(resp.Body)
	if r.trace != nil {
		status, preview := "", ""
		if err != nil {
			status = report.Failed
		}
		if r.html.IncludePayloads {
			preview = r.payload(string(body))
		}
		r.trace.Reply(request, fmt.Sprintf("HTTP %d", resp.StatusCode), preview, status)
	}

	_ = resp.Body.Close()

	if err != nil {
		return nil, err
	}

	bodyStr := string(body)

	requestHeaders := req.Header.Clone()
	requestHeaders.Set("Host", req.Host)

	result := Result{
		Path:                req.URL.Path,
		Query:               req.URL.RawQuery,
		RequestMethod:       req.Method,
		RequestHeaders:      requestHeaders,
		RequestCookies:      req.Cookies(),
		RequestBody:         actualRequestBody(req),
		ResponseBody:        bodyStr,
		ResponseContentType: resp.Header.Get("Content-Type"),
		ResponseStatusCode:  resp.StatusCode,
		ResponseStatus:      resp.Status,
		ResponseHeaders:     resp.Header,
	}

	// launch script in cmd interface
	if v.AfterRequestScript != "" {
		i := r.trace.Start(report.Client, "AfterRequestScript · "+filepath.Base(v.AfterRequestScript))
		err := runCommand(v.AfterRequestScript, v.AfterRequestScriptTimeout)
		r.trace.Finish(i, err != nil)
		if err != nil {
			return nil, err
		}
	}

	var initialMockErrors []error
	if r.config.Mocks != nil {
		i := r.trace.Start(report.Client, "Mock assertions")
		result.AssertionSummaries, initialMockErrors = r.config.Mocks.CheckCalls(req.Context())
		r.trace.Finish(i, len(initialMockErrors) > 0)
		result.Errors = append(result.Errors, initialMockErrors...)
		// load before setVariablesFromResponse below, so response vars win on name collision
		vars.Load(r.config.Mocks.CapturedVariables())
	}

	if err := setVariablesFromResponse(vars, v, result.ResponseContentType, bodyStr, resp.StatusCode); err != nil {
		return nil, err
	}

	vars.Load(testVariables)
	v = vars.Apply(v)

	for i, attempt := range attempts {
		check := v.PreparedChecks[i]
		event := r.trace.Start(r.storages.participant(check.Name), "Expect")
		err := attempt.Expect(check.Options)
		r.trace.Finish(event, err != nil)
		if err != nil {
			result.Errors = append(result.Errors, fmt.Errorf("check storage %q: %w", check.Name, err))
		}
	}
	result.Test = v
	for _, c := range r.checkers {
		event := -1
		if _, storage := c.(storageRegistry); !storage && r.trace != nil {
			event = r.trace.Start(report.Client, fmt.Sprintf("Assertions · %T", c))
		}
		if storage, ok := c.(storageRegistry); ok && r.trace != nil {
			storage.trace = r.trace
			storage.dialects = r.storages.dialects
			c = storage
		}
		errs, err := checkContext(req.Context(), c, v, &result)
		if event >= 0 {
			r.trace.Finish(event, err != nil || len(errs) > 0)
		}
		if err != nil {
			return nil, err
		}
		result.Errors = append(result.Errors, errs...)
	}

	if r.config.Mocks != nil && hasEventually(v, r.config.Mocks) {
		result.Errors = append(result.Errors, r.config.Mocks.LateErrors(initialMockErrors)...)
	}

	return &result, nil
}

func (r *scenarioRunner) resolveTestVariables(values map[string]string) (map[string]string, error) {
	resolved := maps.Clone(values)
	for name, value := range values {
		generated, err := variables.Generate(value, r.config.VariableFunctions)
		if err != nil {
			return nil, fmt.Errorf("variable %q: %w", name, err)
		}
		resolved[name] = generated
	}

	return resolved, nil
}

func setVariablesFromResponse(target *variableSet, t *Test, contentType, body string, statusCode int) error {
	varTemplates, ok := t.VariablesToSet[statusCode]
	if !ok {
		return nil
	}

	isJSON := strings.Contains(contentType, "json") && body != ""

	vars, err := fromResponse(varTemplates, body, isJSON)
	if err != nil {
		return err
	}

	if vars == nil {
		return nil
	}

	target.Merge(vars)

	return nil
}

func checkHasFocused(tests []*Test) bool {
	for _, test := range tests {
		if test.Status == "focus" {
			return true
		}
	}

	return false
}

func hasEventually(test *Test, m *mocks.Mocks) bool {
	for _, db := range test.DatabaseChecks {
		if db.Eventually != nil {
			return true
		}
	}

	return m.HasEventually()
}

const (
	statusBroken  = "broken"
	statusSkipped = "skipped"
)
