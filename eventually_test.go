package gonkey

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRejectInvalidEventually(t *testing.T) {
	for name, body := range map[string]string{
		"missing check":   "  dbChecks: [{eventually: {timeout: 1s}}]",
		"missing timeout": "  dbChecks: [{dbQuery: select, dbResponse: [], eventually: {}}]",
		"null policy":     "  dbChecks: [{dbQuery: select, dbResponse: [], eventually: null}]",
		"active retry":    "  retry: {count: 1}\n  dbChecks: [{dbQuery: select, dbResponse: [], eventually: {timeout: 1s}}]",
		"nested retry":    "  retry: {count: 1}\n  mocks: {s: {strategy: sequence, sequence: [{strategy: nop, calls: 1, eventually: {timeout: 1s}}]}}",
		"zero calls":      "  mocks: {s: {strategy: nop, calls: 0, eventually: {timeout: 1s}}}",
		"case level":      "  cases: [{eventually: {timeout: 2s}}]",
		"top level":       "  eventually: {timeout: 1s}",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "case.yaml")
			if err := os.WriteFile(path, []byte("- name: config\n"+body+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := newYAMLLoader(path).Load(); err == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
}
