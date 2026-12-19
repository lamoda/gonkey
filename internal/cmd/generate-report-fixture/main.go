// Command generate-report-fixture builds a repeatable offline workload.
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"strings"
	"time"

	"github.com/lamoda/gonkey/v2/internal/report"
)

func main() {
	suites := flag.Int("suites", 100, "suite count")
	files := flag.Int("files", 1000, "file count")
	tests := flag.Int("tests", 5000, "test count")
	cases := flag.Int("cases", 10000, "case count")
	deps := flag.Int("dependencies", 100, "dependency count")
	events := flag.Int("events", 100000, "event count")
	seed := flag.Uint64("seed", 42, "random seed")
	dir := flag.String("output", "./tmp/large-report", "output directory")
	flag.Parse()
	if *suites < 1 || *files < 1 || *tests < *files || *cases < *tests || *deps < 1 || *events < 0 {
		log.Fatal("require positive suites, dependencies and cases >= tests >= files >= 1")
	}
	s := report.New(*dir, "Checkout API", "fixture")
	s.Started = time.Unix(1700000000, 0).UTC()
	for i := range *suites {
		s.Suites = append(s.Suites, fmt.Sprintf("suite-%03d", i))
	}
	for i := range *cases {
		test := i % *tests
		if i >= *tests && i < *tests+300 {
			test = 0
		}
		file := test % *files
		suite := s.Suites[file%max(1, *suites-1)]
		name := fmt.Sprintf("Checkout / order %d", test)
		if test == 1 {
			name = "Checkout - order 0"
		}
		if test == 2 {
			name += strings.Repeat(" · long name", 40)
		}
		s.Plan(&report.Case{Suite: suite, File: fmt.Sprintf("%s/orders-%d.yaml", suite, file), Test: name,
			Name: fmt.Sprintf("Variant %d", i), Method: "POST", Path: "/orders"})
	}
	generate(s, *deps, *events, *seed)
	s.Duration = "12m0s"
	if err := s.Close(); err != nil {
		log.Fatal(err)
	}
}

func generate(s *report.Site, deps, remaining int, seed uint64) {
	random := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // Reproducible fixture data.
	active := len(s.Cases)
	for i := range s.Cases {
		if i%20 == 3 {
			active--
		}
	}
	for i, c := range s.Cases {
		c.Status = report.Passed
		c.Duration = "125ms"
		d := report.Detail{}
		switch i % 20 {
		case 1:
			c.Status = report.Failed
			d.Errors = []string{"Response assertion failed"}
		case 2:
			c.Status = "broken"
			d.Errors = []string{"HTTP transport error"}
		case 3:
			c.Status = "skipped"
			s.Write(i, d)

			continue
		}
		n := remaining / active
		if i == 0 {
			n = min(500, max(n, remaining/2))
		}
		active--
		remaining -= n
		start := s.Started.Add(time.Duration(i) * 50 * time.Millisecond)
		if i == 0 {
			c.Duration = "500ms"
		}
		var target string
		for j := range n {
			e := report.Event{At: start.Add(time.Duration(j/2) * time.Millisecond), From: report.Service,
				To: report.Mock + "payment", Label: "POST /charge"}
			switch {
			case j == 0:
				e.From, e.To, e.Label = report.Client, report.Service, "POST /orders"
			case j == n-1:
				e.To, e.Label = report.Client, "HTTP 200"
				if c.Status == "broken" {
					e.Label, e.Status = "HTTP transport error", report.Failed
				}
			case j%2 == 1:
				if deps > 1 && j%3 != 1 {
					e.To = fmt.Sprintf("%sbackend-%d", report.Mock, random.IntN(deps-1))
					e.Label = "GET /items"
				}
				target = e.To
				e.Unordered = j%19 == 0
			default:
				e.From, e.To, e.Label = target, report.Service, "HTTP 200"
				e.Status = report.Passed
				e.Unordered = (j-1)%19 == 0
			}
			d.Events = append(d.Events, e)
		}
		s.Write(i, d)
	}
}
