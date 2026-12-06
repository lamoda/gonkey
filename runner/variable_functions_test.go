package runner

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"uuid"

	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
	"github.com/lamoda/gonkey/v2/variables"
)

func TestVariableFunctions(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("X-Literal", r.Header.Get("X-Literal"))
		_, _ = io.Copy(w, r.Body)
	}))
	t.Cleanup(srv.Close)

	testsDir := filepath.Join("testdata", "variable-functions")
	runners := map[string]func(*testing.T, map[string]VariableFunction){
		"RunWithTesting": func(t *testing.T, functions map[string]VariableFunction) {
			RunWithTesting(t, &RunWithTestingParams{Server: srv, TestsDir: testsDir, VariableFunctions: functions})
		},
		"RunWithMultiDb": func(t *testing.T, functions map[string]VariableFunction) {
			RunWithMultiDb(t, &RunWithMultiDbParams{Server: srv, TestsDir: testsDir, VariableFunctions: functions})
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
	r := New(&Config{
		Variables: variables.New(),
		VariableFunctions: map[string]VariableFunction{
			"generateUUID4": func() (string, error) { return "", wantErr },
		},
	}, yaml_file.NewLoader(filepath.Join("testdata", "variable-functions")), NewConsoleHandler().HandleTest)

	err := r.Run()
	if !errors.Is(err, wantErr) || !strings.Contains(err.Error(), `test Generate a UUID error: variable "id": function "generateUUID4"`) {
		t.Fatalf("expected generator error with test, variable, and function names, got %v", err)
	}
}
