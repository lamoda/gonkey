package yaml_file

import (
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/variables"
)

const requestOriginal = `{"reqParam": "{{ $reqParam }}"}`
const requestApplied = `{"reqParam": "reqParam_value"}`

func TestParse_EniromentVariables(t *testing.T) {
	t.Setenv("testResp", "resp_val")
	t.Setenv("testPath", "path_value")

	tests, err := parseTestDefinitionFile("testdata/variables-enviroment.yaml")
	testutils.Require(t).NoError(err)

	testOriginal := &tests[0]

	vars := variables.New()
	testApplied := vars.Apply(testOriginal)

	testutils.Assert(t).Equal("/some/path/path_value", testApplied.Path())

	resp, ok := testApplied.GetResponse(200)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("resp_val", resp)
}

func TestParseTestsWithVariables(t *testing.T) {
	tests, err := parseTestDefinitionFile("testdata/variables.yaml")
	testutils.Require(t).NoError(err)

	testOriginal := &tests[0]

	vars := variables.New()
	vars.Load(testOriginal.GetVariables())
	testutils.Assert(t).NoError(err)

	testApplied := vars.Apply(testOriginal)

	// check that original test is not changed
	checkOriginal(t, testOriginal, false)

	checkApplied(t, testApplied, false)
}

func TestParseTestsWithCombinedVariables(t *testing.T) {
	tests, err := parseTestDefinitionFile("testdata/combined-variables.yaml")
	testutils.Require(t).NoError(err)

	testOriginal := &tests[0]

	vars := variables.New()
	vars.Load(testOriginal.GetCombinedVariables())
	testutils.Assert(t).NoError(err)

	testApplied := vars.Apply(testOriginal)

	// check that original test is not changed
	checkOriginal(t, testOriginal, true)

	checkApplied(t, testApplied, true)

	secondTest := &tests[1]
	vars.Load(secondTest.GetCombinedVariables())
	secondApplied := vars.Apply(secondTest)
	secondMock := secondApplied.ServiceMocks()["server"].(map[string]any)
	testutils.Assert(t).Equal(`{"reqParam": "second_value"}`, secondMock["body"])
	testutils.Assert(t).Equal([]any{
		map[string]any{"kind": "headerIs", "header": "X-Req-Param", "value": "second_value"},
	}, secondMock["requestConstraints"])

	originalMock := testOriginal.ServiceMocks()["server"].(map[string]any)
	testutils.Assert(t).Equal(requestOriginal, originalMock["body"])
}

func checkOriginal(t *testing.T, test models.TestInterface, combined bool) {
	t.Helper()

	req, err := test.ToJSON()
	testutils.Assert(t).NoError(err)
	testutils.Assert(t).Equal(requestOriginal, string(req))

	testutils.Assert(t).Equal("{{ $method }}", test.GetMethod())
	testutils.Assert(t).Equal("/some/path/{{ $pathPart }}", test.Path())
	testutils.Assert(t).Equal("{{ $query }}", test.ToQuery())
	testutils.Assert(t).Equal(map[string]string{"header1": "{{ $header }}"}, test.Headers())

	headers, ok := test.GetResponseHeaders(200)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal(map[string]string{"Foo": "{{ $header }}", "X-Static": "Bar"}, headers)

	resp, ok := test.GetResponse(200)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("{{ $resp }}", resp)

	resp, ok = test.GetResponse(404)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("{{ $respRx }}", resp)

	if combined {
		resp, ok = test.GetResponse(501)
		testutils.Assert(t).True(ok)
		testutils.Assert(t).Equal("{{ $newVar }} - {{ $redefinedVar }}", resp)
	}
}

func checkApplied(t *testing.T, test models.TestInterface, combined bool) {
	t.Helper()

	req, err := test.ToJSON()
	testutils.Assert(t).NoError(err)
	testutils.Assert(t).Equal(requestApplied, string(req))

	testutils.Assert(t).Equal("POST", test.GetMethod())
	testutils.Assert(t).Equal("/some/path/part_of_path", test.Path())
	testutils.Assert(t).Equal("?query_val", test.ToQuery())
	testutils.Assert(t).Equal(map[string]string{"header1": "header_val"}, test.Headers())

	headers, ok := test.GetResponseHeaders(200)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal(map[string]string{"Foo": "header_val", "X-Static": "Bar"}, headers)

	headers, ok = test.GetResponseHeaders(404)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal(map[string]string{"Foo": "$matchRegexp(^[0-9.]+$)"}, headers)

	resp, ok := test.GetResponse(200)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("resp_val", resp)

	resp, ok = test.GetResponse(404)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("$matchRegexp(^[0-9.]+$)", resp)

	resp, ok = test.GetResponse(500)
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("existingVar_Value - {{ $notExistingVar }}", resp)

	raw, ok := test.ServiceMocks()["server"]
	testutils.Assert(t).True(ok)
	mockMap, ok := raw.(map[string]any)
	testutils.Assert(t).True(ok)
	mockBody, ok := mockMap["body"]
	testutils.Assert(t).True(ok)
	testutils.Assert(t).Equal("{\"reqParam\": \"reqParam_value\"}", mockBody)

	if combined {
		resp, ok = test.GetResponse(501)
		testutils.Assert(t).True(ok)
		t.Log(resp)
		testutils.Assert(t).Equal("some_value - redefined_value", resp)
	}
}
