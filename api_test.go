package gonkey_test

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/lamoda/gonkey/v2"
)

func TestRunSummaryAndReports(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("GONKEY_FILE_FILTER", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	t.Cleanup(server.Close)
	file := filepath.Join(t.TempDir(), "cases.yaml")
	const cases = `
- name: pass
  method: GET
  path: /
  response:
    200: ""
- name: mismatch
  method: GET
  path: /
  response:
    201: ""
- name: pending
  status: skipped
  method: GET
  path: /
  response:
    200: ""
- name: unavailable
  status: broken
  method: GET
  path: /
  response:
    200: ""
`
	if err := os.WriteFile(file, []byte(cases), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		format, pattern string
		count           int
	}{{"v1", "*-testsuite.xml", 1}, {"v2", "*-result.json", 2}} {
		t.Run(tc.format, func(t *testing.T) {
			dir := t.TempDir()
			summary, err := gonkey.Run(t.Context(), server.URL, file, gonkey.WithAllure(dir, tc.format))
			if err != nil {
				t.Fatal(err)
			}
			want := gonkey.Summary{Total: 4, Failed: 1, Skipped: 1, Broken: 1}
			if *summary != want {
				t.Fatalf("summary = %+v, want %+v", summary, want)
			}
			files, err := filepath.Glob(filepath.Join(dir, tc.pattern))
			if err != nil || len(files) != tc.count {
				t.Fatalf("reports = %v, err = %v", files, err)
			}
			if tc.format == "v1" {
				checkAllureXML(t, files[0])
			}
		})
	}
}

func TestRunRejectsUnknownDefault(t *testing.T) {
	summary, err := gonkey.Run(t.Context(), "", t.TempDir(), gonkey.WithDefaultStorage("missing"))
	if summary != nil || err == nil {
		t.Fatalf("summary = %v, err = %v", summary, err)
	}
}

func checkAllureXML(t *testing.T, file string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var suite struct {
		XMLName xml.Name `xml:"urn:model.allure.qatools.yandex.ru test-suite"`
		Cases   []struct {
			Name        string `xml:"name"`
			Status      string `xml:"status,attr"`
			Failure     string `xml:"failure>message"`
			Attachments []struct {
				Source string `xml:"source,attr"`
				Size   int64  `xml:"size,attr"`
			} `xml:"attachments>attachment"`
		} `xml:"test-cases>test-case"`
	}
	if err := xml.Unmarshal(data, &suite); err != nil {
		t.Fatal(err)
	}
	if len(suite.Cases) != 2 {
		t.Fatalf("got %d XML cases, want 2", len(suite.Cases))
	}
	passed, failed := suite.Cases[0], suite.Cases[1]
	if passed.Name != "pass" || passed.Status != "passed" || failed.Name != "mismatch" || failed.Status != "failed" || failed.Failure == "" {
		t.Fatalf("unexpected XML results: %+v", suite.Cases)
	}
	for _, c := range suite.Cases {
		if len(c.Attachments) != 2 {
			t.Fatalf("%s: missing request or response attachment", c.Name)
		}
		for _, a := range c.Attachments {
			info, err := os.Stat(filepath.Join(filepath.Dir(file), a.Source))
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() != a.Size {
				t.Errorf("%s: attachment size %d, XML reports %d", a.Source, info.Size(), a.Size)
			}
		}
	}
}
