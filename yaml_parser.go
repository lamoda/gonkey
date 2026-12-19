package gonkey

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"strings"
	"text/template"
	"time"

	"github.com/lamoda/gonkey/v2/internal/eventually"
	"github.com/lamoda/gonkey/v2/internal/yamlcompat"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/variables"
)

const (
	gonkeyVariableLeftPart  = "{{ $"
	gonkeyProtectSubstitute = "!protect!"
)

var gonkeyProtectTemplate = regexp.MustCompile(`{{\s*\$`)

func parseTestDefinitionFile(absPath string) ([]*Test, error) {
	return parseCases(absPath, nil)
}
func parseCases(absPath string, record func(*Test, string, string, int)) ([]*Test, error) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s:\n%w", absPath, err)
	}

	var testDefinitions []testDefinition

	// reading the test source file
	if err := yamlcompat.UnmarshalTestDefinitions(data, &testDefinitions); err != nil {
		return nil, fmt.Errorf("failed to unmarshall %s:\n%w", absPath, err)
	}
	// Keep the legacy string decoding (including leading zeros) for HTTP.
	var typed []struct {
		Variables map[string]any `yaml:"variables"`
	}
	if bytes.Contains(data, []byte("variables")) {
		if err := yamlcompat.UnmarshalTestDefinitions(data, &typed); err != nil {
			return nil, err
		}
		for i, d := range typed {
			testDefinitions[i].typedVariables = d.Variables
			for k, v := range d.Variables {
				if v == nil {
					testDefinitions[i].Variables[k] = ""
				}
			}
		}
	}
	for i := range testDefinitions {
		normalizeTestDefinition(&testDefinitions[i])
	}

	var tests []*Test

	for i := range testDefinitions {
		testCases, err := makeTestFromDefinition(absPath, testDefinitions[i])
		if err != nil {
			return nil, err
		}

		if record != nil {
			for j, t := range testCases {
				name := "default"
				if len(testDefinitions[i].Cases) > 0 {
					name = testDefinitions[i].Cases[j].Name
					if name == "" {
						name = fmt.Sprintf("#%d", j+1)
					}
				}
				record(t, testDefinitions[i].Name, name, i)
			}
		}
		tests = append(tests, testCases...)
	}

	return tests, nil
}

func normalizeTestDefinition(definition *testDefinition) {
	normalizeStringAnyMap(definition.MocksDefinition)
	normalizeStringAnyMap(definition.MockSettingsDefinition)
	for i := range definition.Cases {
		c := &definition.Cases[i]
		normalizeStringAnyMap(c.RequestArgs)
		normalizeStringAnyMap(c.BeforeScriptArgs)
		normalizeStringAnyMap(c.AfterRequestScriptArgs)
		normalizeStringAnyMap(c.DbQueryArgs)
		normalizeStringAnyMap(c.DbResponseArgs)
		normalizeStringAnyMap(c.Variables)
		for _, responseArgs := range c.ResponseArgs {
			normalizeStringAnyMap(responseArgs)
		}
	}
}

func normalizeStringAnyMap(values map[string]any) {
	for key, value := range values {
		values[key] = yamlcompat.Normalize(value)
	}
}

func substituteArgs(tmpl string, args map[string]any) (string, error) {
	tmpl = gonkeyProtectTemplate.ReplaceAllString(tmpl, gonkeyProtectSubstitute)

	compiledTmpl, err := template.New("").Parse(tmpl)
	if err != nil {
		return "", err
	}

	buf := &bytes.Buffer{}

	if err := compiledTmpl.Execute(buf, args); err != nil {
		return "", err
	}

	tmpl = strings.ReplaceAll(buf.String(), gonkeyProtectSubstitute, gonkeyVariableLeftPart)

	return tmpl, nil
}

func substituteArgsToMap(tmpl map[string]string, args map[string]any) (map[string]string, error) {
	res := make(map[string]string)
	for key, value := range tmpl {
		var err error
		res[key], err = substituteArgs(value, args)
		if err != nil {
			return nil, err
		}
	}

	return res, nil
}

// Make tests from the given test definition.
func makeTestFromDefinition(filePath string, testDefinition testDefinition) ([]*Test, error) {
	var tests []*Test

	retry, err := compilePolicies(testDefinition)
	if err != nil {
		return nil, fmt.Errorf("%s: test %q: %w", filePath, testDefinition.Name, err)
	}

	if testDefinition.RequestFromFile != nil {
		body, err := loadJSONBody(filePath, testDefinition.RequestFromFile)
		if err != nil {
			return nil, fmt.Errorf("requestFromFile: %w", err)
		}
		testDefinition.RequestTmpl = body
	}

	if testDefinition.ResponseFromFile != nil {
		body, err := loadJSONBody(filePath, testDefinition.ResponseFromFile)
		if err != nil {
			return nil, fmt.Errorf("responseFromFile: %w", err)
		}
		if testDefinition.ResponseTmpls == nil {
			testDefinition.ResponseTmpls = make(map[int]string)
		}
		testDefinition.ResponseTmpls[200] = body
	}

	base := Test{
		Name:                      testDefinition.Name,
		Description:               testDefinition.Description,
		Status:                    testDefinition.Status,
		Filename:                  filePath,
		Method:                    testDefinition.Method,
		RequestURL:                testDefinition.RequestURL,
		QueryParams:               testDefinition.QueryParams,
		Request:                   testDefinition.RequestTmpl,
		Form:                      testDefinition.Form,
		Headers:                   testDefinition.HeadersVal,
		Cookies:                   testDefinition.CookiesVal,
		Responses:                 testDefinition.ResponseTmpls,
		ResponseHeaders:           testDefinition.ResponseHeaders,
		ComparisonParams:          testDefinition.ComparisonParams,
		FixtureFiles:              testDefinition.FixtureFiles,
		FixturesListMultiDb:       testDefinition.FixturesListMultiDb,
		MocksDefinition:           testDefinition.MocksDefinition,
		MockSettingsDefinition:    testDefinition.MockSettingsDefinition,
		Pause:                     testDefinition.PauseValue,
		Retry:                     retry,
		BeforeScript:              testDefinition.BeforeScriptParams.PathTmpl,
		BeforeScriptTimeout:       testDefinition.BeforeScriptParams.Timeout,
		AfterRequestScript:        testDefinition.AfterRequestScriptParams.PathTmpl,
		AfterRequestScriptTimeout: testDefinition.AfterRequestScriptParams.Timeout,
		Variables:                 testDefinition.Variables,
		CombinedVariables:         testDefinition.Variables,
		TypedVariables:            testDefinition.typedVariables,
		VariablesToSet:            testDefinition.VariablesToSet,
		DefaultDatabaseCheck: DatabaseCheck{
			Query:    testDefinition.DbQueryTmpl,
			Response: testDefinition.DbResponseTmpl,
		},
		Allure: testDefinition.Allure,
	}

	base.PreparedChecks, err = compilePreparedChecks(testDefinition)
	if err != nil {
		return nil, err
	}
	if len(testDefinition.Cases) == 0 {
		checks, err := compileDatabaseChecks(testDefinition.DatabaseChecks, nil)
		base.DatabaseChecks = checks

		return []*Test{&base}, err
	}

	requestTmpl := testDefinition.RequestTmpl
	beforeScriptPathTmpl := testDefinition.BeforeScriptParams.PathTmpl
	afterRequestScriptPathTmpl := testDefinition.AfterRequestScriptParams.PathTmpl
	requestURLTmpl := testDefinition.RequestURL
	queryParamsTmpl := testDefinition.QueryParams
	headersValTmpl := testDefinition.HeadersVal
	cookiesValTmpl := testDefinition.CookiesVal
	responseHeadersTmpl := testDefinition.ResponseHeaders
	combinedVariables := make(map[string]string, len(testDefinition.Variables))
	maps.Copy(combinedVariables, testDefinition.Variables)
	typed := make(map[string]any)
	maps.Copy(typed, testDefinition.typedVariables)

	// produce as many tests as cases defined
	for caseIdx := range testDefinition.Cases {
		testCase := &testDefinition.Cases[caseIdx]
		test := base

		if testCase.Description != "" {
			test.Description = testCase.Description
		}

		switch {
		case testCase.Name != "":
			test.Name = fmt.Sprintf("%s #%d (%s)", test.Name, caseIdx+1, testCase.Name)
		default:
			test.Name = fmt.Sprintf("%s #%d", test.Name, caseIdx+1)
		}

		// substitute RequestArgs to different parts of request
		test.RequestURL, err = substituteArgs(requestURLTmpl, testCase.RequestArgs)
		if err != nil {
			return nil, err
		}

		test.Request, err = substituteArgs(requestTmpl, testCase.RequestArgs)
		if err != nil {
			return nil, err
		}

		test.QueryParams, err = substituteArgs(queryParamsTmpl, testCase.RequestArgs)
		if err != nil {
			return nil, err
		}

		test.Headers, err = substituteArgsToMap(headersValTmpl, testCase.RequestArgs)
		if err != nil {
			return nil, err
		}

		test.Cookies, err = substituteArgsToMap(cookiesValTmpl, testCase.RequestArgs)
		if err != nil {
			return nil, err
		}

		// substitute ResponseArgs to different parts of response
		test.Responses = make(map[int]string)
		for status, tpl := range testDefinition.ResponseTmpls {
			args, ok := testCase.ResponseArgs[status]
			if ok {
				// found args for response status
				test.Responses[status], err = substituteArgs(tpl, args)
				if err != nil {
					return nil, err
				}
			} else {
				// not found args, using response as is
				test.Responses[status] = tpl
			}
		}

		test.ResponseHeaders = make(map[int]map[string]string)
		for status, respHeaders := range responseHeadersTmpl {
			args, ok := testCase.ResponseArgs[status]
			if ok {
				// found args for response status
				test.ResponseHeaders[status], err = substituteArgsToMap(respHeaders, args)
				if err != nil {
					return nil, err
				}
			} else {
				// not found args, using response as is
				test.ResponseHeaders[status] = respHeaders
			}
		}

		test.BeforeScript, err = substituteArgs(beforeScriptPathTmpl, testCase.BeforeScriptArgs)
		if err != nil {
			return nil, err
		}

		test.AfterRequestScript, err = substituteArgs(afterRequestScriptPathTmpl, testCase.AfterRequestScriptArgs)
		if err != nil {
			return nil, err
		}

		test.DefaultDatabaseCheck.Query, err = substituteArgs(testDefinition.DbQueryTmpl, testCase.DbQueryArgs)
		if err != nil {
			return nil, err
		}

		for key, value := range testCase.Variables {
			combinedVariables[key] = variables.Text(value)
			typed[key] = value
		}
		test.CombinedVariables = maps.Clone(combinedVariables)
		test.TypedVariables = maps.Clone(typed)

		if testCase.DbResponse != nil {
			test.DefaultDatabaseCheck.Response = testCase.DbResponse
		} else {
			test.DefaultDatabaseCheck.Response, err = substituteDatabaseResponse(testDefinition.DbResponseTmpl, testCase.DbResponseArgs)
			if err != nil {
				return nil, err
			}
		}

		test.DatabaseChecks, err = compileDatabaseChecks(testDefinition.DatabaseChecks, testCase)
		if err != nil {
			return nil, err
		}
		tests = append(tests, &test)
	}

	return tests, nil
}

func compileRetryPolicy(policy retryPolicy) (RetryPolicy, error) {
	if policy.Count < 0 {
		return RetryPolicy{}, errors.New("retry.count must be non-negative")
	}

	retry := RetryPolicy{Count: policy.Count}
	if policy.Frequency == "" {
		return retry, nil
	}

	frequency, err := time.ParseDuration(policy.Frequency)
	if err != nil {
		return RetryPolicy{}, fmt.Errorf("retry.frequency: %w", err)
	}
	if frequency < 0 {
		return RetryPolicy{}, errors.New("retry.frequency must be non-negative")
	}
	retry.Frequency = frequency

	return retry, nil
}

func compilePreparedChecks(testDefinition testDefinition) ([]PreparedStorageCheck, error) {
	var checks []PreparedStorageCheck
	if testDefinition.LegacyKafka != nil {
		return nil, errors.New("move top-level kafka to dbChecks with dbName and options")
	}
	for i := range testDefinition.DatabaseChecks {
		check := &testDefinition.DatabaseChecks[i]
		if check.Options == nil {
			continue
		}
		if check.DbQueryTmpl != "" || check.DbResponseTmpl != nil {
			return nil, fmt.Errorf("dbChecks on %q: options cannot be combined with dbQuery or dbResponse", check.DbName)
		}
		normalizeStringAnyMap(check.Options)
		checks = append(checks, PreparedStorageCheck{Name: check.DbName, Options: check.Options})
	}

	return checks, nil
}

func compileDatabaseChecks(definitions []yamlDatabaseCheck, testCase *caseData) ([]DatabaseCheck, error) {
	checks := make([]DatabaseCheck, 0, len(definitions))
	for i := range definitions {
		definition := &definitions[i]
		if definition.Options != nil {
			continue
		}
		check := DatabaseCheck{
			Name:     definition.DbName,
			Query:    definition.DbQueryTmpl,
			Response: definition.DbResponseTmpl,
		}
		if definition.Eventually.Kind != 0 {
			var fields map[string]any
			if err := definition.Eventually.Load(&fields); err != nil {
				return nil, fmt.Errorf("eventually: %w", err)
			}
			p, err := eventually.Parse(fields)
			if err != nil {
				return nil, err
			}
			check.Eventually = p
		}
		if testCase != nil {
			var err error
			check.Query, err = substituteArgs(check.Query, testCase.DbQueryArgs)
			if err != nil {
				return nil, err
			}
			check.Response, err = substituteDatabaseResponse(check.Response, testCase.DbResponseArgs)
			if err != nil {
				return nil, err
			}
		}
		if check.Eventually != nil && strings.TrimSpace(check.Query) == "" {
			return nil, fmt.Errorf("dbChecks[%d]: eventually requires a non-empty dbQuery", i)
		}
		checks = append(checks, check)
	}

	return checks, nil
}

func substituteDatabaseResponse(templates []string, args map[string]any) ([]string, error) {
	if templates == nil {
		return nil, nil
	}
	rows := make([]string, len(templates))
	for i, tmpl := range templates {
		row, err := substituteArgs(tmpl, args)
		if err != nil {
			return nil, err
		}
		rows[i] = row
	}

	return rows, nil
}

func compilePolicies(testDefinition testDefinition) (RetryPolicy, error) {
	if err := validateEventually(testDefinition); err != nil {
		return RetryPolicy{}, err
	}

	return compileRetryPolicy(testDefinition.Retry)
}

func validateEventually(testDefinition testDefinition) error {
	for i := range testDefinition.Cases {
		if testDefinition.Cases[i].Eventually.Kind != 0 {
			return fmt.Errorf("cases[%d]: eventually belongs on a dbCheck or mock definition", i)
		}
	}
	if testDefinition.Eventually.Kind != 0 {
		return errors.New("eventually belongs on a dbCheck or mock definition")
	}
	for i := range testDefinition.DatabaseChecks {
		d := &testDefinition.DatabaseChecks[i]
		if d.Eventually.Kind == 0 {
			continue
		}
		if testDefinition.Retry.Count > 0 {
			return fmt.Errorf("dbChecks[%d]: retry and eventually cannot be combined", i)
		}
		if d.Options != nil || strings.TrimSpace(d.DbQueryTmpl) == "" || d.DbResponseTmpl == nil {
			return fmt.Errorf("dbChecks[%d]: eventually requires dbQuery and dbResponse", i)
		}
	}
	for name, raw := range testDefinition.MocksDefinition {
		if err := mocks.ValidateEventually(raw, testDefinition.Retry.Count > 0); err != nil {
			return fmt.Errorf("mock %q: %w", name, err)
		}
	}

	return nil
}
