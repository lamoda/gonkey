package gonkey

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func TestDontFollowRedirects(t *testing.T) {
	srv := testServerRedirect()
	defer srv.Close()

	RunTests(t, srv.URL, filepath.Join("testdata", "dont-follow-redirects"))
}

func testServerRedirect() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/redirect-url", http.StatusFound)
	}))
}

func TestBuildAllureDefaultLabels(t *testing.T) {
	t.Parallel()

	type labelsInput struct {
		AllureDefaultLabels            []AllureLabel
		AllurePackage, AllureTestClass string
	}
	tests := []struct {
		name   string
		params *labelsInput
		want   []AllureLabel
	}{
		{
			name: "legacy fields override custom labels",
			params: &labelsInput{
				AllureDefaultLabels: []AllureLabel{
					{Name: "layer", Value: "Integration"},
					{Name: "package", Value: "cron"},
				},
				AllurePackage:   "api",
				AllureTestClass: "UsersHandler",
			},
			want: []AllureLabel{
				{Name: "layer", Value: "Integration"},
				{Name: "package", Value: "api"},
				{Name: "testClass", Value: "UsersHandler"},
			},
		},
		{
			name: "empty legacy fields do not overwrite custom package/testClass",
			params: &labelsInput{
				AllureDefaultLabels: []AllureLabel{
					{Name: "layer", Value: "Integration"},
					{Name: "package", Value: "cron"},
					{Name: "testClass", Value: "CronHandler"},
				},
			},
			want: []AllureLabel{
				{Name: "layer", Value: "Integration"},
				{Name: "package", Value: "cron"},
				{Name: "testClass", Value: "CronHandler"},
			},
		},
		{
			name: "empty name or value labels are dropped",
			params: &labelsInput{
				AllureDefaultLabels: []AllureLabel{
					{Name: "layer", Value: "Integration"},
					{Name: "team", Value: ""},
					{Name: "", Value: "Orders shipment"},
				},
				AllurePackage:   "api",
				AllureTestClass: "UsersHandler",
			},
			want: []AllureLabel{
				{Name: "layer", Value: "Integration"},
				{Name: "package", Value: "api"},
				{Name: "testClass", Value: "UsersHandler"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var opts runOptions
			p := tt.params
			err := WithAllureLabels(append(p.AllureDefaultLabels, AllureLabel{Name: "package", Value: p.AllurePackage}, AllureLabel{Name: "testClass", Value: p.AllureTestClass})...)(&opts)
			testutils.Require(t).NoError(err)
			testutils.Assert(t).Equal(tt.want, opts.labels)
		})
	}
}
