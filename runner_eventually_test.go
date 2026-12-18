package gonkey

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/mocks"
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
  fixtures: [seed]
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
	r := newRunner(&runnerConfig{Host: "http://service", Variables: newVariables(), Mocks: services, MocksLoader: mocks.NewLoader(services)}, newYAMLLoader(path),
		func(test *Test, execute testExecutor) error {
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
	r.storages = countingStorage(&fixtures)
	r.client.Transport = retryTestTransport(func(*http.Request) (*http.Response, error) {
		requests++
		call()

		return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	})
	r.AddCheckers(NewQueryChecker(t.Context(), func(context.Context, string) ([]string, error) {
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
