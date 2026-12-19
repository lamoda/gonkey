package mocks

import (
	"bufio"
	"fmt"
	"net"
	"net/http"

	"github.com/lamoda/gonkey/v2/internal/report"
)

// Observe attaches a case trace until the returned cleanup function is called.
func (m *Mocks) Observe(t *report.Trace) func() {
	m.observation.Lock()
	for _, s := range m.mocks {
		s.trace.Store(t)
	}
	return func() {
		defer m.observation.Unlock()
		for _, s := range m.mocks {
			s.trace.CompareAndSwap(t, nil)
		}
	}
}

type observedWriter struct {
	http.ResponseWriter
	code        int
	strategy    string
	constraints int
	failed      bool
}

func (w *observedWriter) WriteHeader(code int) {
	if w.code == 0 && code >= 200 {
		w.code = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *observedWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = 200
	}
	return w.ResponseWriter.Write(b)
}
func (w *observedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *observedWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	w.code = -1
	return http.NewResponseController(w.ResponseWriter).Hijack()
}
func (w *observedWriter) selected(d *Definition) {
	w.strategy = d.strategyName
	if w.strategy == "" {
		w.strategy = fmt.Sprintf("%T", d.replyStrategy)
	}
}
func (w *observedWriter) finish(t *report.Trace, i int) {
	if w.code == 0 {
		w.code = 200
	}
	label := fmt.Sprintf("HTTP %d · %s", w.code, w.strategy)
	if w.code < 0 {
		label = "connection hijacked · " + w.strategy
	}
	if w.constraints > 0 {
		status := report.Passed
		if w.failed {
			status = report.Failed
		}
		label += fmt.Sprintf(" · %d constraints %s", w.constraints, status)
	}
	status := ""
	if w.constraints > 0 {
		status = report.Passed
	}
	if w.failed {
		status = report.Failed
	}
	t.Reply(i, label, "", status)
}
