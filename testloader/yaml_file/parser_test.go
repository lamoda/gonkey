package yaml_file

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/variables"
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
	tmpfile, err := os.CreateTemp("../..", "tmpfile_")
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

	expectedMultiDb := models.FixturesMultiDb([]models.Fixture{
		{DbName: "conn1", Files: []string{"path/fixture3.yaml"}},
		{DbName: "conn2", Files: []string{"path/fixture4.yaml"}},
	})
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

	vars := variables.New()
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
