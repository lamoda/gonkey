package gonkey

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lamoda/gonkey/v2/internal/report"
	"github.com/lamoda/gonkey/v2/mocks"
)

// HTMLReportOptions controls the offline site. Only JSON objects and arrays
// are eligible for opt-in body previews. Headers are always omitted.
type HTMLReportOptions struct {
	Directory       string
	IncludePayloads bool
	MaxPayloadBytes int
	HiddenFields    []string
	StorageTypes    map[string]string
}

// WithHTMLReport adds a run-level output alongside console and Allure.
func WithHTMLReport(o HTMLReportOptions) Option {
	if o.Directory == "" {
		o.Directory = "gonkey-report"
	}
	if o.MaxPayloadBytes <= 0 {
		o.MaxPayloadBytes = 4096
	}

	return func(opts *runOptions) error { opts.html = &o; return nil }
}

func (r *scenarioRunner) plan() *report.Site {
	root := filepath.Clean(r.loader.testsLocation)
	version := "development"
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, mod := range append(info.Deps, &info.Main) {
			if mod.Path == "github.com/lamoda/gonkey/v2" && mod.Version != "" {
				version = mod.Version
			}
		}
	}
	r.storages.dialects = maps.Clone(r.storages.dialects)
	if r.storages.dialects == nil {
		r.storages.dialects = map[string]string{}
	}
	maps.Copy(r.storages.dialects, r.html.StorageTypes)
	site := report.New(r.html.Directory, filepath.Base(root), version)
	rel := func(path string) string {
		p, err := filepath.Rel(root, path)
		if err != nil {
			return filepath.Base(path)
		}

		return filepath.ToSlash(p)
	}
	r.loader.onPath = func(path string, dir bool) {
		if dir {
			if path != r.loader.testsLocation {
				site.Suites = append(site.Suites, rel(path))
			}

			return
		}
		if filepath.Clean(path) == root {
			root = filepath.Dir(root)
		}
		site.Files = append(site.Files, rel(path))
	}
	r.loader.onCase = func(t *Test, test, name string, definition int) {
		path, _, _ := strings.Cut(t.RequestURL, "?")
		site.Plan(&report.Case{Definition: definition, Planned: r.declarations(t),
			Suite: rel(filepath.Dir(t.Filename)), File: rel(t.Filename), Test: test, Name: name, Method: t.Method, Path: path})
	}

	return site
}

func (r storageRegistry) participant(name string) string {
	if name == "" {
		name = r.defaultName
	}
	if name == "" {
		name = "default"
	}

	if dialect := r.dialects[name]; dialect != "" {
		name += " (" + dialect + ")"
	}

	return report.Storage + name
}

func operation(query string) string {
	for word := range strings.FieldsSeq(query) {
		switch strings.ToUpper(word) {
		case "SELECT", "WITH", "SHOW", "EXISTS", "GET", "COUNT":
			return "Check · " + strings.ToUpper(word)
		}

		break
	}

	return "Storage check"
}

func (r *scenarioRunner) record(s *report.Site, index int, start time.Time, res *Result, err error) {
	c := r.item
	c.Duration = time.Since(start).Round(time.Microsecond).String()
	d := report.Detail{Events: r.trace.Snapshot()}
	switch {
	case errors.Is(err, errTestSkipped):
		c.Status = statusSkipped
	case errors.Is(err, errTestBroken):
		c.Status = statusBroken
	case err != nil || res == nil:
		c.Status = statusBroken
		msg := fmt.Sprintf("Execution stopped (%T)", err)
		if n := len(d.Events); n > 0 && d.Events[n-1].Status == report.Failed {
			msg = d.Events[n-1].Label + " failed"
		}
		if errors.Is(err, context.Canceled) {
			msg = "Canceled"
		}
		if errors.Is(err, context.DeadlineExceeded) {
			msg = "Deadline exceeded"
		}
		d.Errors = append(d.Errors, msg)
	case res.Passed():
		c.Status = report.Passed
	default:
		c.Status = report.Failed
		for _, e := range res.Errors {
			msg := fmt.Sprintf("Assertion failed (%T)", e)
			if check, ok := errors.AsType[*CheckError](e); ok {
				msg = string(check.Category) + " assertion failed"
			}
			if m, ok := errors.AsType[*mocks.Error](e); ok {
				msg = "Mock assertion failed · " + m.ServiceName
			}
			if mismatch, ok := errors.AsType[*mocks.CallsMismatchError](e); ok {
				d.FailedMocks = append(d.FailedMocks, report.Mock+mismatch.ServiceName)
				msg += fmt.Sprintf(" · expected %d, got %d", mismatch.Expected, mismatch.Actual)
			}
			d.Errors = append(d.Errors, msg)
		}
	}
	s.Write(index, d)
}

func (r *scenarioRunner) payload(raw string) string {
	if !r.html.IncludePayloads || !utf8.ValidString(raw) {
		return ""
	}
	var data any
	if json.Unmarshal([]byte(raw), &data) != nil {
		return ""
	}
	switch data.(type) {
	case map[string]any, []any:
	default:
		return ""
	}
	hidden := map[string]bool{}
	normalize := strings.NewReplacer("-", "", "_", "", " ", "")
	for _, key := range append([]string{
		"authorization", "proxyauthorization", "cookie", "setcookie", "apikey", "xapikey",
		"token", "accesstoken", "refreshtoken", "idtoken", "xauthtoken", "password", "secret", "clientsecret",
	}, r.html.HiddenFields...) {
		hidden[normalize.Replace(strings.ToLower(key))] = true
	}
	var mask func(any)
	mask = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, value := range x {
				if hidden[normalize.Replace(strings.ToLower(k))] {
					x[k] = "[hidden]"
				} else {
					mask(value)
				}
			}
		case []any:
			for _, value := range x {
				mask(value)
			}
		}
	}
	mask(data)
	b, _ := json.Marshal(data)
	if n := r.html.MaxPayloadBytes; len(b) > n {
		return strings.ToValidUTF8(string(b[:n]), "") + "… [truncated]"
	}

	return string(b)
}

func (r *scenarioRunner) declarations(t *Test) []string {
	var names []string
	for name := range t.MocksDefinition {
		names = append(names, report.Mock+name)
	}
	add := func(name string) { names = append(names, r.storages.participant(name)) }
	if len(t.FixtureFiles) > 0 {
		add("")
	}
	for _, x := range t.FixturesListMultiDb {
		add(x.DbName)
	}
	for _, x := range t.AllDatabaseChecks() {
		add(x.Name)
	}
	for _, x := range t.PreparedChecks {
		add(x.Name)
	}

	return names
}
