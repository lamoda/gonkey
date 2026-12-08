package runner

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/output/allure_report/allure2"
)

func TestRunWithMultiDbReportsPreparedRequest(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("GONKEY_FILE_FILTER", "")
	t.Setenv("GONKEY_ALLURE_FORMAT", "json")
	reportDir := t.TempDir()
	t.Setenv("GONKEY_ALLURE_DIR", reportDir)

	testsFile := filepath.Join(t.TempDir(), "test.yaml")
	if err := os.WriteFile(testsFile, []byte(`
- name: request
  method: "{{ $method }}"
  path: /items
  headers:
    X-Example: "{{ $value }}"
  variables:
    method: get
    value: resolved
  response:
    200: ok
`), 0o600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("X-Example") != "resolved" {
			t.Errorf("unexpected request: %s %v", r.Method, r.Header)
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	RunWithMultiDb(t, &RunWithMultiDbParams{Server: server, TestsDir: testsFile})

	files, err := filepath.Glob(filepath.Join(reportDir, "*-result.json"))
	if err != nil || len(files) != 1 {
		t.Fatalf("want one Allure JSON result, got %v (error: %v)", files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	var report allure2.Result
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	for _, step := range report.Steps {
		for _, param := range step.Parameters {
			if param.Name != "method" {
				continue
			}
			if param.Value != http.MethodGet {
				t.Errorf("reported method = %q, want GET", param.Value)
			}
			for _, attachment := range step.Attachments {
				if attachment.Name != "Request Headers" {
					continue
				}
				headers, err := os.ReadFile(filepath.Join(reportDir, attachment.Source))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(headers), "X-Example: resolved") {
					t.Errorf("reported headers = %q, want X-Example: resolved", headers)
				}

				return
			}
			t.Fatal("request headers attachment not found")
		}
	}
	t.Fatal("reported request method not found")
}
