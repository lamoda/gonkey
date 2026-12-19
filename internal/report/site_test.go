package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func TestStableIDs(t *testing.T) {
	s := New(t.TempDir(), "", "")
	name := strings.Repeat("A/B", 500)
	for _, test := range []string{name, strings.ReplaceAll(name, "/", " "), name} {
		s.Plan(&Case{Test: test, Name: "one"})
	}
	other := New(t.TempDir(), "", "")
	other.Plan(&Case{Test: "inserted"})
	other.Plan(&Case{Test: name, Name: "one"})
	if s.Cases[0].ID != other.Cases[1].ID {
		t.Fatal("unstable ID")
	}
	ids := map[string]bool{}
	for _, c := range s.Cases {
		if len(c.ID) > 80 || strings.Contains(c.ID, "/") || ids[c.ID] {
			t.Fatal(c.ID)
		}
		ids[c.ID] = true
	}
}

func TestConcurrentTrace(t *testing.T) {
	var wg sync.WaitGroup
	for _, label := range []string{"first", "second"} {
		trace := &Trace{}
		for range 100 {
			wg.Go(func() { trace.Add(Event{Label: label}) })
		}
		t.Cleanup(func() {
			events := trace.Snapshot()
			if len(events) != 100 {
				t.Fatal(len(events))
			}
			for i, e := range events {
				if e.Label != label || i > 0 && e.At.Before(events[i-1].At) {
					t.Fatal(e)
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkSite(b *testing.B) {
	dir := b.TempDir()
	b.ReportAllocs()
	for b.Loop() {
		s := New(dir, "benchmark", "dev")
		for i := range 1000 {
			s.Plan(&Case{File: "test.yaml", Test: strconv.Itoa(i)})
		}
		events := make([]Event, 10)
		for i := range events {
			events[i] = Event{From: Client, To: Service, Label: "GET /", Unordered: i == 9}
		}
		for i := range s.Cases {
			s.Write(i, Detail{Events: events})
		}
		if err := s.Close(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestUnknownOrderPage(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, "suite", "dev")
	s.Plan(&Case{Test: strings.Repeat("長", 500) + "</script>", Name: "unverified"})
	s.Write(0, Detail{Events: []Event{{From: Client, To: Storage + "cache", Label: "Load fixtures", Unordered: true}}})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(dir, "tests", s.Cases[0].ID+".html"))
	if err != nil {
		t.Fatal(err)
	}
	golden, err := os.ReadFile("testdata/unknown.golden")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(page, bytes.TrimSpace(golden)) || bytes.Contains(page, []byte("長</script>")) {
		t.Error("unsafe or missing unordered event")
	}
}

func TestWriteFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := New(path, "", "").Close(); err == nil {
		t.Fatal("missing write error")
	}
}
