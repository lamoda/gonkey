package testrunner

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
	"github.com/lamoda/gonkey/v2/variables"
)

func TestEventuallyLifecycle(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "count")
	t.Setenv("GONKEY_SCRIPT_COUNT", filepath.Join(dir, "calls"))
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho call >> \"$GONKEY_SCRIPT_COUNT\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "scenario.yaml")
	definition := fmt.Sprintf(`
- name: asynchronous side effects
  method: POST
  path: /orders
  beforeScript: {path: %q}
  afterRequestScript: {path: %q}
  mocks:
    notify:
      strategy: constant
      statusCode: 200
      calls: 1
      eventually: {timeout: 1s}
  dbChecks:
    - dbQuery: SELECT status
      dbResponse: ['{"status":"ready"}']
      eventually: {timeout: 1s, interval: 1ms}
  cases:
    - name: first
    - name: second
`, script, script)
	if err := os.WriteFile(path, []byte(definition), 0600); err != nil {
		t.Fatal(err)
	}
	services := mocks.NewNop("notify")
	var requests, fixtures, queries, scenarios int
	call := func() {
		services.Service("notify").ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
	}
	r := New(&Config{Host: "http://service", Variables: variables.New(), Mocks: services, MocksLoader: mocks.NewLoader(services)}, yaml_file.NewLoader(path),
		func(test *models.Test, execute Executor) error {
			scenarios++
			result, err := execute(test)
			if err != nil {
				return err
			}
			if len(result.DatabaseResult) != 1 || len(result.AssertionSummaries) != 2 {
				t.Fatal(result)
			}
			if scenarios == 1 {
				if !result.Passed() {
					t.Fatal(result.Errors)
				}
			} else if result.Passed() || !strings.Contains(fmt.Sprint(result.Errors), "actual 2") {
				t.Fatalf("missing late call: %v", result.Errors)
			}

			return nil
		})
	r.loadFixtures = func(*models.Test) error { fixtures++; return nil }
	r.client.Transport = retryTestTransport(func(*http.Request) (*http.Response, error) {
		requests++
		call()

		return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	r.AddCheckers(response_db.NewCheckerWithQuery(func(string) ([]string, error) {
		queries++
		if queries%2 == 1 {
			return nil, nil
		}
		if scenarios == 2 {
			call()
		}

		return []string{`{"status":"ready"}`}, nil
	}))
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(os.Getenv("GONKEY_SCRIPT_COUNT"))
	if err != nil || strings.Count(string(data), "call") != 4 || requests != 2 || fixtures != 2 || queries != 4 {
		t.Fatal(string(data), err, requests, fixtures, queries)
	}
}
