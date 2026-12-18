package gonkey

import (
	"testing"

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
