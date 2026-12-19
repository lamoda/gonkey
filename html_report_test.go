package gonkey

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lamoda/gonkey/v2/internal/report"
	"github.com/lamoda/gonkey/v2/internal/testutils"
	"github.com/lamoda/gonkey/v2/mocks"
)

func readReportFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	testutils.Require(t).NoError(err)
	if !utf8.Valid(b) || strings.Contains(string(b), "LEAK") || strings.Contains(string(b), "<img") {
		t.Fatalf("unsafe output in %s", path)
	}

	return string(b)
}

func catalogIndex(t *testing.T, dir string) report.Index {
	t.Helper()
	var index report.Index
	data := readReportFile(t, filepath.Join(dir, "assets/catalog.js"))
	testutils.Require(t).NoError(json.Unmarshal([]byte(strings.TrimPrefix(data, "const catalog=")), &index))

	return index
}

func validatePage(t *testing.T, path string) string {
	t.Helper()
	page := readReportFile(t, path)
	ids := map[string]bool{}
	for _, match := range regexp.MustCompile(` (id|href|src)="([^"]+)"`).FindAllStringSubmatch(page, -1) {
		if match[1] == "id" {
			if ids[match[2]] {
				t.Fatal("duplicate id", match[2])
			}
			ids[match[2]] = true

			continue
		}
		_, err := os.Stat(filepath.Join(filepath.Dir(path), match[2]))
		testutils.Require(t).NoError(err)
	}

	return page
}

func TestHTMLReportRun(t *testing.T) {
	t.Setenv("HTTP_PROXY", "")
	m := mocks.NewNop("payment", "idle")
	require := testutils.Require(t)
	require.NoError(m.Start())
	defer m.Shutdown()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/buy" {
			resp, err := http.Get("http://" + m.Service("payment").ServerAddr() + "/charge?token=LEAK")
			if err != nil {
				t.Error(err)
				return
			}
			_ = resp.Body.Close()
		}
		w.Header().Set("Set-Cookie", "LEAK")
		_, _ = w.Write([]byte("LEAK"))
	}))
	defer server.Close()
	root, dir := t.TempDir(), t.TempDir()
	require.NoError(os.Mkdir(filepath.Join(root, "orders"), 0o700))
	require.NoError(os.WriteFile(filepath.Join(root, "orders/test.yaml"), []byte(`
- name: '</script><img onerror=alert(1)>'
  method: GET
  path: /buy
  headers: {Authorization: LEAK}
  mocks:
    payment: {strategy: constant, body: ok, statusCode: 201}
    idle: {strategy: nop}
  dbQuery: SELECT LEAK
  dbResponse: []
  response: {200: LEAK}
  cases:
    - name: first
    - name: second
- name: mismatch
  method: GET
  path: /fail
  response: {400: no}
- name: skipped
  status: skipped
- name: broken
  status: broken
`), 0o600))
	query := func(context.Context, string) ([]string, error) { return []string{}, nil }
	result, err := Run(t.Context(), server.URL, root, WithMocks(m), WithHTMLReport(HTMLReportOptions{Directory: dir}),
		WithStorage("orders", Storage{Checker: NewQueryChecker(t.Context(), query)}), WithDefaultStorage("orders"))
	require.NoError(err)
	if result.Failed != 1 {
		t.Fatalf("%+v", result)
	}
	index := catalogIndex(t, dir)
	validatePage(t, filepath.Join(dir, "index.html"))
	if index.Tests != 4 || len(index.Files) != 1 || len(index.Suites) != 1 || index.Nodes[report.Mock+"payment"].Observed != 2 ||
		index.Nodes[report.Mock+"idle"].Observed != 0 || index.Nodes[report.Storage+"orders"].Passed != 2 {
		t.Fatalf("%+v", index)
	}
	var golden strings.Builder
	for i, c := range index.Cases {
		page := validatePage(t, filepath.Join(dir, "tests", c.ID+".html"))
		_, tail, _ := strings.Cut(page, `id="detail">`)
		raw, _, _ := strings.Cut(tail, "</script>")
		var d report.Detail
		require.NoError(json.Unmarshal([]byte(raw), &d))
		if i > 0 && d.Previous != index.Cases[i-1].ID || i+1 < len(index.Cases) && d.Next != index.Cases[i+1].ID {
			t.Fatal("broken links")
		}
		fmt.Fprintln(&golden, c.Name, c.Status, len(d.Errors))
		for _, e := range d.Events {
			fmt.Fprintln(&golden, e.From, "→", e.To, strings.TrimSpace(e.Label+" "+e.Status))
		}
	}
	expected, err := os.ReadFile("testdata/html-report.golden")
	require.NoError(err)
	if golden.String() != string(expected) {
		t.Fatalf("unexpected events\n%s", golden.String())
	}
}

func TestHTMLReportInterrupted(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(t.TempDir(), "test.yaml")
	require := testutils.Require(t)
	require.NoError(os.WriteFile(file, []byte("- {name: early, method: GET, path: /}\n"+
		"- {name: later, mocks: {offline: {strategy: nop}}}\n"), 0o600))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := Run(ctx, "http://localhost", file, WithHTMLReport(HTMLReportOptions{Directory: dir}))
	if err == nil {
		t.Fatal("expected canceled request")
	}
	index := catalogIndex(t, dir)
	if index.Nodes[report.Mock+"offline"] == nil || !index.Partial || index.Counts["broken"] != 1 || index.Counts[report.Unknown] != 1 {
		t.Fatalf("%+v", index)
	}
	for _, c := range index.Cases {
		validatePage(t, filepath.Join(dir, "tests", c.ID+".html"))
	}
}

func TestPayload(t *testing.T) {
	r := scenarioRunner{html: &HTMLReportOptions{IncludePayloads: true, HiddenFields: []string{"private"}, MaxPayloadBytes: 90}}
	got := r.payload(`{"a":[{"X-Api-Key":"LEAK","access_token":"LEAK","Private":"LEAK"}],"z":"` + strings.Repeat("я", 200) + `"}`)
	if strings.Contains(got, "LEAK") || !strings.Contains(got, "truncated") || !utf8.ValidString(got) || r.payload("\xff") != "" {
		t.Fatal(got)
	}
}
