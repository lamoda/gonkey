package testrunner

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lamoda/gonkey/v2/checker/response_body"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
	"github.com/lamoda/gonkey/v2/variables"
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
				vars := variables.New()
				vars.Set("previous", "original")
				var reports []*models.Result
				var fixtureLoads, requests int
				r := New(&Config{Host: "http://service", Variables: vars}, yaml_file.NewLoader(path),
					func(test *models.Test, execute Executor) error {
						_, err := execute(test)
						return err
					})
				r.loadFixtures = func(*models.Test) error {
					fixtureLoads++
					return nil
				}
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
				r.AddCheckers(response_body.NewChecker())
				r.AddOutput(retryTestOutput(func(result *models.Result) error {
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
				if got := vars.Apply(&models.Test{Request: "{{ $previous }}/{{ $event }}"}).Request; got != tt.wantVars {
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

type retryTestOutput func(*models.Result) error

func (fn retryTestOutput) Process(result *models.Result) error {
	return fn(result)
}
