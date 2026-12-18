package gonkey

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lamoda/gonkey/v2/mocks"
)

func TestRetryPolicy(t *testing.T) {
	tests := []struct {
		name        string
		count       int
		statusCodes []int
		wantPassed  bool
		wantError   bool
		wantVars    string
	}{
		{
			name:        "passes before exhausting retries",
			count:       4,
			statusCodes: []int{404, 202, 200},
			wantPassed:  true,
			wantVars:    "original/ready",
		},
		{
			name:        "reports the last failure when exhausted",
			count:       2,
			statusCodes: []int{404, 404, 202},
			wantVars:    "original/{{ $event }}",
		},
		{
			name:        "zero retries",
			statusCodes: []int{404},
			wantVars:    "pending/{{ $event }}",
		},
		{
			name:        "transport error stops retries",
			count:       2,
			statusCodes: []int{404, 0},
			wantError:   true,
			wantVars:    "original/{{ $event }}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "retry.yaml")
			definition := fmt.Sprintf(`
- name: wait for event
  pause: 1
  retry:
    count: %d
    frequency: 2s
  fixtures: [seed]
  method: POST
  path: /events/{{ $previous }}
  request: poll
  response:
    200: ready
  variables_to_set:
    404: previous
    200: event
  cases:
    - name: poll
`, tt.count)
			if err := os.WriteFile(path, []byte(definition), 0600); err != nil {
				t.Fatal(err)
			}

			synctest.Test(t, func(t *testing.T) {
				vars := newVariables()
				vars.Set("previous", "original")
				var reports []*Result
				var fixtureLoads, requests int
				r := newRunner(&runnerConfig{Host: "http://service", Variables: vars}, newYAMLLoader(path),
					func(test *Test, execute testExecutor) error {
						_, err := execute(test)
						return err
					})
				r.storages = countingStorage(&fixtureLoads)
				start := time.Now()
				transportError := errors.New("transport failed")
				r.client.Transport = retryTestTransport(func(req *http.Request) (*http.Response, error) {
					if requests >= len(tt.statusCodes) {
						t.Fatal("sent one more request than expected")
					}
					if elapsed, want := time.Since(start), time.Second+time.Duration(requests)*2*time.Second; elapsed != want {
						t.Errorf("request %d sent after %v, want %v", requests+1, elapsed, want)
					}
					body, err := io.ReadAll(req.Body)
					_ = req.Body.Close()
					if err != nil || string(body) != "poll" || req.URL.Path != "/events/original" {
						t.Errorf("request path = %q, body = %q, read error = %v", req.URL.Path, body, err)
					}

					status := tt.statusCodes[requests]
					requests++
					if status == 0 {
						return nil, transportError
					}
					responseBody := "pending"
					if status == http.StatusOK {
						responseBody = "ready"
					}

					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(responseBody))}, nil
				})
				r.AddCheckers(bodyChecker{})
				r.AddOutput(retryTestOutput(func(result *Result) error {
					reports = append(reports, result)
					return nil
				}))

				err := r.Run()
				if tt.wantError {
					if !errors.Is(err, transportError) || len(reports) != 0 {
						t.Errorf("run error = %v, reports = %d, want transport error and no reports", err, len(reports))
					}
				} else {
					if err != nil || len(reports) != 1 {
						t.Fatalf("run error = %v, reports = %d, want one report", err, len(reports))
					}
					result := reports[0]
					if result.ResponseStatusCode != tt.statusCodes[len(tt.statusCodes)-1] || result.Passed() != tt.wantPassed {
						t.Errorf("reported status = %d, passed = %t", result.ResponseStatusCode, result.Passed())
					}
				}
				if requests != len(tt.statusCodes) || fixtureLoads != 1 {
					t.Errorf("requests = %d, fixture loads = %d, want %d and 1", requests, fixtureLoads, len(tt.statusCodes))
				}
				if got := vars.Apply(&Test{Request: "{{ $previous }}/{{ $event }}"}).Request; got != tt.wantVars {
					t.Errorf("exported variables = %q, want %q", got, tt.wantVars)
				}
			})
		})
	}
}

type retryTestTransport func(*http.Request) (*http.Response, error)

func (fn retryTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

type retryTestOutput func(*Result) error

func (fn retryTestOutput) Process(result *Result) error {
	return fn(result)
}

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
