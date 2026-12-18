package gonkey

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

var testsYAMLData = `
- method: POST
  path: /jsonrpc/v2/orders.nr
  request:
    '{
      "jsonrpc": "2.0",
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "method": "orders.nr",
      "params": [
        {
          "amount": 1,
          "prefix": "ru"
        }
      ]
    }'
  response:
    200:
      '{
         "result": [
           {
             "nr": "number",
             "prefix": "ru",
             "vc": "vc"
           }
         ],
         "id": "550e8400-e29b-41d4-a716-446655440000",
         "jsonrpc": "2.0"
       }'
  cases:
    - requestArgs:
        foo: 'Hello world'
        bar: 42
      responseArgs:
        200:
          foo: 'Hello world'
          bar: 42
    - requestArgs:
        foo: 'Hello world'
        bar: 42
      responseArgs:
        200:
          foo: 'Hello world'
          bar: 42
      variables:
        newVar: some_value
`

func TestInvalidRetryPolicy(t *testing.T) {
	tests := []struct {
		retry     string
		wantField string
	}{
		{retry: "count: -1", wantField: "retry.count"},
		{retry: "frequency: -2s", wantField: "retry.frequency"},
		{retry: "frequency: often", wantField: "retry.frequency"},
	}
	for _, tt := range tests {
		t.Run(tt.retry, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "retry.yaml")
			definition := "- name: invalid policy\n  retry:\n    " + tt.retry + "\n"
			if err := os.WriteFile(path, []byte(definition), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := parseTestDefinitionFile(path)
			if err == nil || !strings.Contains(err.Error(), tt.wantField) || !strings.Contains(err.Error(), "invalid policy") {
				t.Errorf("error = %v, want test name and %q", err, tt.wantField)
			}
		})
	}
}

func TestParseTestsWithCases(t *testing.T) {
	tmpfile, err := os.CreateTemp(".", "tmpfile_")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name())

	if _, err := fmt.Fprint(tmpfile, testsYAMLData); err != nil {
		t.Fatal(err)
	}

	tests, err := parseTestDefinitionFile(tmpfile.Name())
	if err != nil {
		t.Error(err)
	}
	if len(tests) != 2 {
		t.Errorf("wait len(tests) == 2, got len(tests) == %d", len(tests))
	}
}

func TestParseTestsWithFixtures(t *testing.T) {
	tests, err := parseTestDefinitionFile("./testdata/with-fixtures.yaml")
	if err != nil {
		t.Error(err)
	}

	testutils.Assert(t).Equal(2, len(tests))

	expectedSimple := []string{"path/fixture1.yaml", "path/fixture2.yaml"}
	testutils.Assert(t).Equal(expectedSimple, tests[0].FixtureFiles)

	expectedMultiDb := []Fixture{
		{DbName: "conn1", Files: []string{"path/fixture3.yaml"}},
		{DbName: "conn2", Files: []string{"path/fixture4.yaml"}},
	}
	testutils.Assert(t).Equal(expectedMultiDb, tests[1].FixturesListMultiDb)
}

func TestParseTestsWithDbChecks(t *testing.T) {
	tests, err := parseTestDefinitionFile("./testdata/with-db-checks.yaml")
	testutils.Require(t).NoError(err)
	testutils.Require(t).Equal(3, len(tests))
	testutils.Assert(t).Equal("", tests[0].DatabaseChecks[0].Name)
	testutils.Assert(t).Equal("connection_name", tests[1].DatabaseChecks[0].Name)

	original := tests[2]
	check := original.DatabaseChecks[0]
	testutils.Assert(t).Equal("connection_name", check.Name)
	testutils.Assert(t).Equal("SELECT id FROM users WHERE id=23 AND tenant={{ $tenant }}", check.Query)
	testutils.Assert(t).Equal([]string{`{"id":23}`}, check.Response)

	vars := newVariables()
	vars.Set("tenant", "1")
	first := vars.Apply(original)
	vars.Set("tenant", "2")
	second := vars.Apply(original)
	testutils.Assert(t).Equal("SELECT id FROM users WHERE id=23 AND tenant=1", first.DatabaseChecks[0].Query)
	testutils.Assert(t).Equal("SELECT id FROM users WHERE id=23 AND tenant=2", second.DatabaseChecks[0].Query)
	testutils.Assert(t).Equal(check, original.DatabaseChecks[0])
}

func TestParseTestsWithRequestAndResponseFromFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "request.json"), []byte(`{"order":[{"amount":12.5,"currency":"RUB"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "response.json"), []byte(`{"order":[{"amount":12.5,"status":"created"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	scenario := `
- method: POST
  path: /orders
  requestFromFile:
    file: request.json
    overrideParams:
      order[0].amount: 1000.01
  responseFromFile:
    file: response.json
    overrideParams:
      order[0].amount: 1000.01
`
	scenarioPath := filepath.Join(dir, "scenario.yaml")
	if err := os.WriteFile(scenarioPath, []byte(scenario), 0o600); err != nil {
		t.Fatal(err)
	}
	tests, err := parseTestDefinitionFile(scenarioPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(tests) != 1 {
		t.Fatalf("expected one test, got %d", len(tests))
	}
	var request, response map[string]any
	if err := json.Unmarshal([]byte(tests[0].Request), &request); err != nil {
		t.Fatal(err)
	}
	if got := request["order"].([]any)[0].(map[string]any)["amount"]; got != float64(1000.01) {
		t.Errorf("request amount = %v, want 1000.01", got)
	}
	responseBody, ok := tests[0].Responses[200]
	if !ok {
		t.Fatal("response for status 200 is missing")
	}
	if err := json.Unmarshal([]byte(responseBody), &response); err != nil {
		t.Fatal(err)
	}
	if got := response["order"].([]any)[0].(map[string]any)["amount"]; got != float64(1000.01) {
		t.Errorf("response amount = %v, want 1000.01", got)
	}
}

func TestNewTestWithCases(t *testing.T) {
	data := testDefinition{
		RequestTmpl: `{"foo": "bar", "hello": {{ .hello }} }`,
		ResponseTmpls: map[int]string{
			200: `{"foo": "bar", "hello": {{ .hello }} }`,
			400: `{"foo": "bar", "hello": {{ .hello }} }`,
		},
		ResponseHeaders: map[int]map[string]string{
			200: {
				"hello": "world",
				"say":   "hello",
			},
			400: {
				"hello": "world",
				"foo":   "bar",
			},
		},
		Cases: []caseData{
			{
				RequestArgs: map[string]any{
					"hello": `"world"`,
				},
				ResponseArgs: map[int]map[string]any{
					200: {
						"hello": "world",
					},
					400: {
						"hello": "world",
					},
				},
			},
			{
				RequestArgs: map[string]any{
					"hello": `"world2"`,
				},
				ResponseArgs: map[int]map[string]any{
					200: {
						"hello": "world2",
					},
					400: {
						"hello": "world2",
					},
				},
			},
		},
	}

	tests, err := makeTestFromDefinition("cases/example.yaml", data)

	if err != nil {
		t.Fatal(err)
	}
	if len(tests) != 2 {
		t.Errorf("wait len(tests) == 2, got len(tests) == %d", len(tests))
	}

	reqData := tests[0].Request

	if !reflect.DeepEqual(reqData, `{"foo": "bar", "hello": "world" }`) {
		t.Errorf("want request %s, got %s", `{"foo": "bar", "hello": "world" }`, reqData)
	}

	filename := tests[0].Filename
	if !reflect.DeepEqual(filename, "cases/example.yaml") {
		t.Errorf("want filename %s, got %s", "cases/example.yaml", filename)
	}

	reqData = tests[1].Request

	if !reflect.DeepEqual(reqData, `{"foo": "bar", "hello": "world2" }`) {
		t.Errorf("want request %s, got %s", `{"foo": "bar", "hello": "world2" }`, reqData)
	}

	filename = tests[1].Filename
	if !reflect.DeepEqual(filename, "cases/example.yaml") {
		t.Errorf("want filename %s, got %s", "cases/example.yaml", filename)
	}
}

func TestRejectInvalidEventually(t *testing.T) {
	for name, body := range map[string]string{
		"missing check":   "  dbChecks: [{eventually: {timeout: 1s}}]",
		"missing timeout": "  dbChecks: [{dbQuery: select, dbResponse: [], eventually: {}}]",
		"null policy":     "  dbChecks: [{dbQuery: select, dbResponse: [], eventually: null}]",
		"active retry":    "  retry: {count: 1}\n  dbChecks: [{dbQuery: select, dbResponse: [], eventually: {timeout: 1s}}]",
		"nested retry":    "  retry: {count: 1}\n  mocks: {s: {strategy: sequence, sequence: [{strategy: nop, calls: 1, eventually: {timeout: 1s}}]}}",
		"zero calls":      "  mocks: {s: {strategy: nop, calls: 0, eventually: {timeout: 1s}}}",
		"case level":      "  cases: [{eventually: {timeout: 2s}}]",
		"top level":       "  eventually: {timeout: 1s}",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "case.yaml")
			if err := os.WriteFile(path, []byte("- name: config\n"+body+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := newYAMLLoader(path).Load(); err == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
}

func TestJSONBodiesFromFiles(t *testing.T) {
	loader := newYAMLLoader("testdata/json-files")
	tests, err := loader.Load()
	if err != nil {
		t.Fatalf("load scenarios: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("expected one scenario, got %d", len(tests))
	}

	var request map[string]any
	if err := json.Unmarshal([]byte(tests[0].Request), &request); err != nil {
		t.Fatalf("parse request body: %v", err)
	}
	assertAmount(t, request, 1000.01)

	responseBody, ok := tests[0].Responses[200]
	if !ok {
		t.Fatal("expected a response for HTTP 200")
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(responseBody), &response); err != nil {
		t.Fatalf("parse response body: %v", err)
	}
	assertAmount(t, response, 1000.01)
}

func assertAmount(t *testing.T, body map[string]any, want float64) {
	t.Helper()
	order, ok := body["order"].([]any)
	if !ok || len(order) != 1 {
		t.Fatalf("expected one order, got %#v", body["order"])
	}
	item, ok := order[0].(map[string]any)
	if !ok {
		t.Fatalf("expected order to be an object, got %#v", order[0])
	}
	if got, ok := item["amount"].(float64); !ok || got != want {
		t.Errorf("order amount = %v, want %v", item["amount"], want)
	}
}
