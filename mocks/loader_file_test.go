package mocks_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
)

func TestFileStrategyOverrides(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "orders.json")
	original := `{"order":[{"id":9007199254740993,"amount":42},{"amount":23}],"status":"pending"}`
	testutils.Require(t).NoError(os.WriteFile(filename, []byte(original), 0o600))

	scenario := fmt.Sprintf(`
- method: GET
  path: /orders
  mocks:
    backend:
      strategy: file
      filename: %q
      overrideParams:
        order[0].amount: 1000.01
        status: confirmed
      statusCode: 202
      headers:
        Content-Type: application/json
`, filename)
	testutils.Require(t).NoError(os.WriteFile(filepath.Join(dir, "scenario.yaml"), []byte(scenario), 0o600))
	tests, err := yaml_file.NewLoader(dir).Load()
	testutils.Require(t).NoError(err)
	if len(tests) != 1 {
		t.Fatalf("got %d scenarios, want 1", len(tests))
	}

	m := mocks.NewNop("backend")
	testutils.Require(t).NoError(mocks.NewLoader(m).Load(tests[0].MocksDefinition))

	response := httptest.NewRecorder()
	m.Service("backend").ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/orders", nil))
	testutils.Assert(t).Equal(http.StatusAccepted, response.Code)
	testutils.Assert(t).Equal("application/json", response.Header().Get("Content-Type"))
	want := `{"order":[{"amount":1000.01,"id":9007199254740993},{"amount":23}],"status":"confirmed"}`
	testutils.Assert(t).Equal(want, response.Body.String())
	content, err := os.ReadFile(filename)
	testutils.Require(t).NoError(err)
	testutils.Assert(t).Equal(original, string(content))
}

func TestFileStrategyOverrideErrors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		body      string
		overrides any
		wantError string
	}{
		{"wrong parameter type", "{}", []any{"order"}, "`overrideParams` must be a map"},
		{"invalid JSON", "plain text", map[string]any{"order": 1}, "failed to parse JSON"},
		{"invalid array index", `{"order":[]}`, map[string]any{"order[0].amount": 1}, `invalid overrideParams path "order[0].amount"`},
		{"empty overrides allow plain text", "plain text\n", map[string]any{}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "response")
			testutils.Require(t).NoError(os.WriteFile(filename, []byte(tc.body), 0o600))
			m := mocks.NewNop("backend")
			err := mocks.NewLoader(m).Load(map[string]any{
				"backend": map[string]any{
					"strategy":       "file",
					"filename":       filename,
					"overrideParams": tc.overrides,
				},
			})
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("got error %v, want %q", err, tc.wantError)
				}
				return
			}
			testutils.Require(t).NoError(err)
			response := httptest.NewRecorder()
			m.Service("backend").ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
			testutils.Assert(t).Equal(tc.body, response.Body.String())
		})
	}
}
