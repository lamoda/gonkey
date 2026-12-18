package testrunner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/cmd_runner"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/output"
	"github.com/lamoda/gonkey/v2/testloader"
	"github.com/lamoda/gonkey/v2/variables"
)

// VariableFunction generates a string value for a test variable.
type VariableFunction = variables.Function

type Config struct {
	Context               context.Context
	Preparers             map[string]models.StoragePreparer
	Host                  string
	FixturesLoader        fixtures.Loader
	FixturesLoaderMultiDb fixtures.LoaderMultiDb
	Mocks                 *mocks.Mocks
	MocksLoader           *mocks.Loader
	Variables             *variables.Variables
	VariableFunctions     map[string]VariableFunction
	HTTPProxyURL          *url.URL
}

type (
	Executor func(*models.Test) (*models.Result, error)
	Handler  func(*models.Test, Executor) error
)

type Runner struct {
	loader               testloader.LoaderInterface
	testExecutionHandler Handler
	output               []output.OutputInterface
	checkers             []checker.CheckerInterface
	client               *http.Client
	loadFixtures         func(*models.Test) error
	loadWithVariables    func(*models.Test, *variables.Variables) error

	config *Config
}

func New(config *Config, loader testloader.LoaderInterface, handler Handler) *Runner {
	r := &Runner{
		config:               config,
		loader:               loader,
		testExecutionHandler: handler,
		client:               newClient(config.HTTPProxyURL),
	}
	r.loadWithVariables = r.loadLegacyFixtures

	return r
}

func (r *Runner) AddOutput(o ...output.OutputInterface) {
	r.output = append(r.output, o...)
}

func (r *Runner) AddCheckers(c ...checker.CheckerInterface) {
	r.checkers = append(r.checkers, c...)
}

func (r *Runner) Run() error {
	tests, err := r.loader.Load()
	if err != nil {
		return err
	}

	// A file can chain requests through declarations, mock captures and
	// variables_to_set. Independent files start from the configured seed.
	seed := variables.New()
	if r.config.Variables != nil {
		seed.Merge(r.config.Variables)
	}
	chains := map[string]*variables.Variables{}
	var mu sync.Mutex
	hasFocused := checkHasFocused(tests)
	for _, loadedTest := range tests {
		test := *loadedTest
		if hasFocused {
			switch test.Status {
			case "focus":
				test.Status = ""
			case "broken":
				// do nothing
			default:
				test.Status = "skipped"
			}
		}

		execute := func(test *models.Test) (*models.Result, error) {
			switch test.Status {
			case "broken":
				return nil, ErrTestBroken
			case "skipped":
				return nil, ErrTestSkipped
			}
			mu.Lock()
			chain := chains[test.Filename]
			if chain == nil || test.Filename == "" {
				chain = variables.New()
				chain.Merge(seed)
				chains[test.Filename] = chain
			}
			local := variables.New()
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
	ErrTestSkipped = errors.New("test was skipped")
	ErrTestBroken  = errors.New("test was broken")
)

// Custom loaders can supply models.Test directly, bypassing YAML validation.
func (r *Runner) validateAssertions(test *models.Test) error {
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

func (r *Runner) executeTest(v *models.Test, vars *variables.Variables) (*models.Result, error) {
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
	local := variables.New()
	local.Functions = r.config.VariableFunctions
	local.Merge(vars)
	for name, value := range v.TypedVariables {
		if _, str := value.(string); !str {
			local.SetValue(name, value)
		}
	}
	if r.loadFixtures != nil {
		err = r.loadFixtures(v)
	} else {
		err = r.loadWithVariables(v, local)
	}
	if err != nil {
		return nil, err
	}
	v = local.Apply(v)

	// reset mocks
	if r.config.Mocks != nil {
		// prevent deriving the definition from previous test
		r.config.Mocks.ResetDefinitions()
		r.config.Mocks.ResetRunningContext()
	}

	// Load definitions and settings together, including settings-only tests.
	if r.config.MocksLoader != nil && (v.MocksDefinition != nil || v.MockSettingsDefinition != nil) {
		if err := r.config.MocksLoader.LoadWithSettings(v.MocksDefinition, v.MockSettingsDefinition); err != nil {
			return nil, err
		}
	}

	// launch script in cmd interface
	if v.BeforeScript != "" {
		if err := cmd_runner.CmdRun(v.BeforeScript, v.BeforeScriptTimeout); err != nil {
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
		attemptVariables := variables.New()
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

func (r *Runner) executeAttempt(v *models.Test, testVariables map[string]string, vars *variables.Variables) (*models.Result, error) {
	req, err := newRequest(r.config.Host, v)
	if err != nil {
		return nil, err
	}

	attempts := make([]models.StorageAttempt, 0, len(v.PreparedChecks))
	defer func() {
		for _, attempt := range slices.Backward(attempts) {
			attempt.Close()
		}
	}()
	for _, check := range v.PreparedChecks {
		adapter := r.config.Preparers[check.Name]
		if adapter == nil {
			return nil, fmt.Errorf("dbChecks: storage %q has no adapter for options", check.Name)
		}
		attempt, err := adapter.Prepare(check.Options)
		if err != nil {
			return nil, fmt.Errorf("prepare storage %q: %w", check.Name, err)
		}
		attempts = append(attempts, attempt)
	}

	if r.config.Context != nil {
		req = req.WithContext(r.config.Context)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, err
	}

	body, err := io.ReadAll(resp.Body)

	_ = resp.Body.Close()

	if err != nil {
		return nil, err
	}

	bodyStr := string(body)

	requestHeaders := req.Header.Clone()
	requestHeaders.Set("Host", req.Host)

	result := models.Result{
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
		if err := cmd_runner.CmdRun(v.AfterRequestScript, v.AfterRequestScriptTimeout); err != nil {
			return nil, err
		}
	}

	var initialMockErrors []error
	if r.config.Mocks != nil {
		result.AssertionSummaries, initialMockErrors = r.config.Mocks.CheckCalls(req.Context())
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
		if err := attempt.Expect(check.Options); err != nil {
			result.Errors = append(result.Errors, fmt.Errorf("check storage %q: %w", check.Name, err))
		}
	}
	result.Test = v
	for _, c := range r.checkers {
		errs, err := checker.CheckContext(req.Context(), c, v, &result)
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

func (r *Runner) loadLegacyFixtures(v *models.Test, vars *variables.Variables) error {
	if r.config.FixturesLoader != nil && v.FixtureFiles != nil {
		if err := fixtures.LoadWithVariables(r.config.FixturesLoader, v.FixtureFiles, vars); err != nil {
			return fmt.Errorf("unable to load fixtures [%s], error:\n%w", strings.Join(v.FixtureFiles, ", "), err)
		}
	}

	if r.config.FixturesLoaderMultiDb != nil && v.FixturesListMultiDb != nil {
		if err := fixtures.LoadWithVariables(r.config.FixturesLoaderMultiDb, v.FixturesListMultiDb, vars); err != nil {
			return fmt.Errorf("unable to load fixtures with db, error:\n%w", err)
		}
	}

	return nil
}

func (r *Runner) resolveTestVariables(values map[string]string) (map[string]string, error) {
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

func setVariablesFromResponse(target *variables.Variables, t *models.Test, contentType, body string, statusCode int) error {
	varTemplates, ok := t.VariablesToSet[statusCode]
	if !ok {
		return nil
	}

	isJSON := strings.Contains(contentType, "json") && body != ""

	vars, err := variables.FromResponse(varTemplates, body, isJSON)
	if err != nil {
		return err
	}

	if vars == nil {
		return nil
	}

	target.Merge(vars)

	return nil
}

func checkHasFocused(tests []*models.Test) bool {
	for _, test := range tests {
		if test.Status == "focus" {
			return true
		}
	}

	return false
}

func hasEventually(test *models.Test, m *mocks.Mocks) bool {
	for _, db := range test.DatabaseChecks {
		if db.Eventually != nil {
			return true
		}
	}

	return m.HasEventually()
}
