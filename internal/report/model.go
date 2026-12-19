package report

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	Client  = "Gonkey"
	Service = "Service under test"
	Mock    = "Mock · "
	Storage = "Storage · "
	Passed  = "passed"
	Failed  = "failed"
	Unknown = "unavailable"
)

type Event struct {
	At              time.Time
	From, To, Label string
	Status          string        `json:",omitempty"`
	Duration        time.Duration `json:",omitempty"`
	Detail          string        `json:",omitempty"`
	Unordered       bool          `json:",omitempty"`
}

// Trace owns one case. Slice position is the sequence number, including
// concurrent calls. Snapshot detaches in-flight replies from the renderer.
type Trace struct {
	mu     sync.Mutex
	events []Event
	counts map[string]int
}

func (t *Trace) Add(e Event) int {
	if t == nil {
		return -1
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if e.At.IsZero() {
		e.At = time.Now()
	}
	if strings.HasPrefix(e.To, Mock) && e.From == Service {
		if t.counts == nil {
			t.counts = map[string]int{}
		}
		t.counts[e.To]++
		e.Label = fmt.Sprintf("#%d %s", t.counts[e.To], e.Label)
	}
	t.events = append(t.events, e)

	return len(t.events) - 1
}

func (t *Trace) Start(to, label string) int {
	return t.Add(Event{From: Client, To: to, Label: label, Status: Unknown})
}

func (t *Trace) Finish(i int, failed bool) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	e := &t.events[i]
	e.Duration = time.Since(e.At)
	e.Status = Passed
	if failed {
		e.Status = Failed
	}
}

func (t *Trace) Reply(i int, label, detail, status string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.events[i]
	now := time.Now()
	response := Event{At: now, From: e.To, To: e.From, Label: label, Detail: detail, Duration: now.Sub(e.At)}
	response.Status = status
	t.events = append(t.events, response)
}

func (t *Trace) Snapshot() []Event {
	t.mu.Lock()
	defer t.mu.Unlock()

	return slices.Clone(t.events)
}
