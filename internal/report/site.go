package report

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

//go:embed assets/* page.html
var files embed.FS

type Case struct {
	Planned                                                     []string `json:"-"`
	Definition                                                  int      `json:"-"`
	ID, Suite, File, Test, Name, Method, Path, Status, Duration string
	Dependencies                                                []string
}
type Detail struct {
	Case

	Previous, Next string
	Events         []Event
	Declared       []string
	Errors         []string
	FailedMocks    []string
}
type Node struct {
	Cases, Tests, Calls, Passed, Failed, Observed int
	tests                                         map[string]bool
}
type Index struct {
	Root, Version, Duration string
	Started                 time.Time
	Suites, Files           []string
	Tests                   int
	Counts                  map[string]int
	Nodes                   map[string]*Node
	Cases                   []*Case
	Partial                 bool
}
type Site struct {
	Index

	Dir   string
	Err   error
	page  *template.Template
	ids   map[string]int
	tests map[string]bool
}

func New(dir, root, version string) *Site {
	s := &Site{Dir: dir,
		Started: time.Now(), Root: root, Version: version,
		Counts: map[string]int{}, Nodes: map[string]*Node{}, Cases: []*Case{},
		ids: map[string]int{}, tests: map[string]bool{}}
	s.page, s.Err = template.ParseFS(files, "page.html")

	return s
}

var unsafeName = regexp.MustCompile("[^a-z0-9]+")

func (s *Site) Plan(c *Case) {
	key := strings.Join([]string{c.File, c.Test, c.Name}, "\x00")
	s.ids[key]++
	slug := unsafeName.ReplaceAllString(strings.ToLower(c.Test), "-")
	sum := sha256.Sum256([]byte(key))
	c.ID = fmt.Sprintf("case-%.32s-%x", slug, sum[:10])
	if n := s.ids[key]; n > 1 {
		c.ID += fmt.Sprintf("-%d", n)
	}
	c.Status = Unknown
	s.Cases = append(s.Cases, c)
}

// Write consumes one case and retains only catalog data and counters.
func (s *Site) Write(i int, d Detail) {
	c := s.Cases[i]
	if i > 0 {
		d.Previous = s.Cases[i-1].ID
	}
	if i+1 < len(s.Cases) {
		d.Next = s.Cases[i+1].ID
	}
	key := fmt.Sprintf("%s\x00%s\x00%d", c.File, c.Test, c.Definition)
	d.Declared = append(d.Declared, c.Planned...)
	c.Planned = nil
	s.tests[key] = true
	s.Counts[c.Status]++
	seen := map[string]bool{Client: false, Service: false}
	for _, name := range d.Declared {
		seen[name] = false
	}
	for _, e := range d.Events {
		seen[e.From] = true
		seen[e.To] = true
	}
	for name, observed := range seen {
		n := s.Nodes[name]
		if n == nil {
			n = &Node{tests: map[string]bool{}}
			s.Nodes[name] = n
		}
		n.Cases++
		n.tests[key] = true
		n.Tests = len(n.tests)
		if observed {
			n.Observed++
		}
		if name != Client && name != Service {
			c.Dependencies = append(c.Dependencies, name)
		}
	}
	for _, name := range d.FailedMocks {
		if node := s.Nodes[name]; node != nil {
			node.Failed++
		}
	}
	slices.Sort(c.Dependencies)
	for _, e := range d.Events {
		for _, name := range []string{e.From, e.To} {
			n := s.Nodes[name]
			n.Calls++
			switch e.Status {
			case Passed:
				n.Passed++
			case Failed:
				n.Failed++
			}
			if e.From == e.To {
				break
			}
		}
	}
	d.Case = *c
	s.render("tests/"+c.ID+".html", "../", d)
}
func (s *Site) Close() error {
	if s.Err != nil {
		return s.Err
	}
	s.Tests = len(s.tests)
	if s.Duration == "" {
		s.Duration = time.Since(s.Started).Round(time.Millisecond).String()
	}
	suites, paths := map[string]bool{}, map[string]bool{}
	for _, v := range s.Suites {
		suites[v] = true
	}
	for _, v := range s.Files {
		paths[v] = true
	}
	for _, c := range s.Cases {
		suites[c.Suite] = true
		paths[c.File] = true
	}
	s.Suites = slices.Sorted(maps.Keys(suites))
	s.Files = slices.Sorted(maps.Keys(paths))
	if s.Files == nil {
		s.Files = []string{}
	}
	if s.Suites == nil {
		s.Suites = []string{}
	}
	dir := filepath.Join(s.Dir, "assets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, name := range []string{"report.css", "report.js"} {
		b, err := files.ReadFile("assets/" + name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			return err
		}
	}
	b, err := json.Marshal(s.Index)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "catalog.js"), append([]byte("const catalog="), b...), 0o644); err != nil {
		return err
	}
	s.render("index.html", "", nil)

	return s.Err
}

func (s *Site) render(path, prefix string, data any) {
	if s.Err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Join(s.Dir, filepath.Dir(path)), 0o755); err != nil {
		s.Err = err
		return
	}
	f, err := os.Create(filepath.Join(s.Dir, path))
	if err != nil {
		s.Err = err
		return
	}
	s.Err = s.page.Execute(f, struct {
		Prefix string
		Data   any
	}{prefix, data})
	if err = f.Close(); s.Err == nil {
		s.Err = err
	}
}
