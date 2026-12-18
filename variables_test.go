package gonkey

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

const requestOriginal = `{"reqParam": "{{ $reqParam }}"}`
const requestApplied = `{"reqParam": "reqParam_value"}`

func TestParse_EniromentVariables(t *testing.T) {
	t.Setenv("testResp", "resp_val")
	t.Setenv("testPath", "path_value")

	tests, err := parseTestDefinitionFile("testdata/variables-enviroment.yaml")
	testutils.Require(t).NoError(err)

	testOriginal := tests[0]

	vars := newVariables()
	testApplied := vars.Apply(testOriginal)

	testutils.Assert(t).Equal("/some/path/path_value", testApplied.RequestURL)

	resp, ok := testApplied.Responses[200]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("resp_val", resp)
}

func TestParseTestsWithVariables(t *testing.T) {
	tests, err := parseTestDefinitionFile("testdata/variables.yaml")
	testutils.Require(t).NoError(err)

	testOriginal := tests[0]

	vars := newVariables()
	vars.Load(testOriginal.Variables)
	testutils.Assert(t).NoError(err)

	testApplied := vars.Apply(testOriginal)

	// check that original test is not changed
	checkOriginal(t, testOriginal, false)

	checkApplied(t, testApplied, false)
}

func TestParseTestsWithCombinedVariables(t *testing.T) {
	tests, err := parseTestDefinitionFile("testdata/combined-variables.yaml")
	testutils.Require(t).NoError(err)

	testOriginal := tests[0]

	vars := newVariables()
	vars.Load(testOriginal.CombinedVariables)
	testutils.Assert(t).NoError(err)

	testApplied := vars.Apply(testOriginal)

	// check that original test is not changed
	checkOriginal(t, testOriginal, true)

	checkApplied(t, testApplied, true)

	secondTest := tests[1]
	vars.Load(secondTest.CombinedVariables)
	secondApplied := vars.Apply(secondTest)
	secondMock := secondApplied.MocksDefinition["server"].(map[string]any)
	testutils.Assert(t).Equal(`{"reqParam": "second_value"}`, secondMock["body"])
	testutils.Assert(t).Equal([]any{
		map[string]any{"kind": "headerIs", "header": "X-Req-Param", "value": "second_value"},
	}, secondMock["requestConstraints"])

	originalMock := testOriginal.MocksDefinition["server"].(map[string]any)
	testutils.Assert(t).Equal(requestOriginal, originalMock["body"])
}

func checkOriginal(t *testing.T, test *Test, combined bool) {
	t.Helper()

	req := test.Request
	testutils.Assert(t).Equal(requestOriginal, req)

	testutils.Assert(t).Equal("{{ $method }}", test.Method)
	testutils.Assert(t).Equal("/some/path/{{ $pathPart }}", test.RequestURL)
	testutils.Assert(t).Equal("{{ $query }}", test.QueryParams)
	testutils.Assert(t).Equal(map[string]string{"header1": "{{ $header }}"}, test.Headers)

	headers, ok := test.ResponseHeaders[200]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal(map[string]string{"Foo": "{{ $header }}", "X-Static": "Bar"}, headers)

	resp, ok := test.Responses[200]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("{{ $resp }}", resp)

	resp, ok = test.Responses[404]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("{{ $respRx }}", resp)

	if combined {
		resp, ok = test.Responses[501]
		testutils.Assert(t).True(ok)
		testutils.Assert(t).Equal("{{ $newVar }} - {{ $redefinedVar }}", resp)
	}
}

func checkApplied(t *testing.T, test *Test, combined bool) {
	t.Helper()

	req := test.Request
	testutils.Assert(t).Equal(requestApplied, req)

	testutils.Assert(t).Equal("POST", test.Method)
	testutils.Assert(t).Equal("/some/path/part_of_path", test.RequestURL)
	testutils.Assert(t).Equal("?query_val", test.QueryParams)
	testutils.Assert(t).Equal(map[string]string{"header1": "header_val"}, test.Headers)

	headers, ok := test.ResponseHeaders[200]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal(map[string]string{"Foo": "header_val", "X-Static": "Bar"}, headers)

	headers, ok = test.ResponseHeaders[404]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal(map[string]string{"Foo": "$matchRegexp(^[0-9.]+$)"}, headers)

	resp, ok := test.Responses[200]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("resp_val", resp)

	resp, ok = test.Responses[404]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("$matchRegexp(^[0-9.]+$)", resp)

	resp, ok = test.Responses[500]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("existingVar_Value - {{ $notExistingVar }}", resp)

	raw, ok := test.MocksDefinition["server"]
	testutils.Assert(t).True(ok)
	mockMap, ok := raw.(map[string]any)
	testutils.Assert(t).True(ok)
	mockBody, ok := mockMap["body"]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("{\"reqParam\": \"reqParam_value\"}", mockBody)

	if combined {
		resp, ok = test.Responses[501]
		testutils.Assert(t).True(ok)
		t.Log(resp)
		testutils.Assert(t).Equal("some_value - redefined_value", resp)
	}
}

func TestEmptyVariablesInMockAndFixtures(t *testing.T) {
	tests, err := parseTestDefinitionFile("testdata/empty-variables.yaml")
	testutils.Require(t).NoError(err)
	scenario := tests[0]
	vars := newVariables()
	vars.Load(scenario.CombinedVariables)
	for _, name := range []string{"phone", "email"} {
		testutils.Assert(t).Equal("", vars.Perform("{{ $"+name+" }}"))
		raw, ok := scenario.TypedVariables[name]
		testutils.Require(t).True(ok)
		vars.SetValue(name, raw)
		value, err := vars.Resolve("{{ $" + name + " }}")
		testutils.Require(t).NoError(err)
		testutils.Assert(t).Equal(nil, value)
	}

	mock := vars.Apply(scenario).MocksDefinition["customer"].(map[string]any)
	testutils.Assert(t).Equal(`{"phone":"","email":"","literal":"null"}`, mock["body"])
}

func TestVariableFunctions(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("X-Literal", r.Header.Get("X-Literal"))
		_, _ = io.Copy(w, r.Body)
	}))
	t.Cleanup(srv.Close)

	testsDir := filepath.Join("testdata", "variable-functions")
	runners := map[string]func(*testing.T, map[string]VariableFunction){
		"RunTests": func(t *testing.T, functions map[string]VariableFunction) {
			RunTests(t, srv.URL, testsDir, WithVariableFunctions(functions))
		},
		"Run": func(t *testing.T, functions map[string]VariableFunction) {
			summary, err := Run(t.Context(), srv.URL, testsDir, WithVariableFunctions(functions))
			if err != nil || !summary.Success {
				t.Fatalf("%+v %v", summary, err)
			}
		},
	}
	for name, run := range runners {
		t.Run(name, func(t *testing.T) {
			calls := 0
			run(t, map[string]VariableFunction{
				"generateUUID4": func() (string, error) {
					calls++

					return uuid.NewV4().String(), nil
				},
			})
			if calls != 3 {
				t.Errorf("generator called %d times, want 3", calls)
			}
		})
	}
}

func TestVariableFunctionError(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("generation failed")
	r := newRunner(&runnerConfig{
		Variables: newVariables(),
		VariableFunctions: map[string]VariableFunction{
			"generateUUID4": func() (string, error) { return "", wantErr },
		},
	}, newYAMLLoader(filepath.Join("testdata", "variable-functions")), (&Summary{}).handleTest)

	err := r.Run()
	if !errors.Is(err, wantErr) || !strings.Contains(err.Error(), `test Generate a UUID error: variable "id": function "generateUUID4"`) {
		t.Fatalf("expected generator error with test, variable, and function names, got %v", err)
	}
}

func Test_PreviousResult(t *testing.T) {
	srv := previousResultServer()
	defer srv.Close()

	RunTests(t, srv.URL, filepath.Join("testdata", "previous-result"))
}

func previousResultServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := []byte("bla")

		type nestedInfo struct {
			NestedField1 string `json:"nested_field_1"`
			NestedField2 string `json:"nested_field_2"`
		}

		if r.URL.Path == "/some/path/json" {
			w.Header().Set("Content-Type", "application/json")

			resp, _ = json.Marshal(&struct {
				Status      string     `json:"status"`
				Other       string     `json:"other"`
				UnusedField string     `json:"unused_field"`
				NestedInfo  nestedInfo `json:"nested_info"`
			}{
				Status:      "status_val",
				Other:       "some_info",
				UnusedField: "useless_info",
				NestedInfo: nestedInfo{
					NestedField1: "nested_val1",
					NestedField2: "nested_val2",
				},
			})
		}

		_, _ = w.Write(resp)
	}))
}
