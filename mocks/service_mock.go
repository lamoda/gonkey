package mocks

import (
	"context"
	"maps"
	"net"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/lamoda/gonkey/v2/internal/report"
)

type ServiceMock struct {
	trace             atomic.Pointer[report.Trace]
	requests          sync.Mutex // serializes validation, strategy selection and reconfiguration
	generation        uint64
	assertions        []*Definition
	inFlight          *mockSnapshot
	server            *http.Server
	listener          net.Listener
	mock              *Definition
	defaultDefinition *Definition
	globalDelay       replyDelay
	sync.RWMutex
	errors []error

	ServiceName string
}

// mockSnapshot holds the last completed observation while a handler is executing.
type mockSnapshot struct {
	errors   []error
	captured map[string]string
	calls    map[*Definition]int
}

func NewServiceMock(serviceName string, mock *Definition) *ServiceMock {
	if mock != nil {
		mock.SetServiceName(serviceName)
	}
	return &ServiceMock{
		mock:              mock,
		assertions:        mock.pendingAssertions(),
		defaultDefinition: mock,
		ServiceName:       serviceName,
	}
}

func (m *ServiceMock) StartServer() error {
	return m.StartServerWithAddr("localhost:0") // loopback, random port
}

func (m *ServiceMock) StartServerWithAddr(addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	m.listener = ln
	m.server = &http.Server{Addr: addr, Handler: m}
	go m.server.Serve(ln)
	return nil
}

func (m *ServiceMock) ShutdownServer(ctx context.Context) error {
	err := m.server.Shutdown(ctx)
	m.listener = nil
	m.server = nil
	return err
}

func (m *ServiceMock) ServerAddr() string {
	if m.listener == nil {
		panic("mock server " + m.ServiceName + " is not started")
	}
	return m.listener.Addr().String()
}

func (m *ServiceMock) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if t := m.trace.Load(); t != nil {
		i := t.Add(report.Event{From: report.Service, To: report.Mock + m.ServiceName, Label: r.Method + " " + r.URL.EscapedPath()})
		ow := &observedWriter{ResponseWriter: w}
		defer ow.finish(t, i)
		w = ow
	}
	reply, generation := m.processRequest(w, r)
	if reply.send == nil {
		return
	}
	// Delayed replies may overlap another request or finish in the next test.
	if errs := reply.send(); len(errs) > 0 {
		m.Lock()
		if generation == m.generation {
			m.errors = append(m.errors, errs...)
		}
		m.Unlock()
	}
}

func (m *ServiceMock) processRequest(w http.ResponseWriter, r *http.Request) (pendingReply, uint64) {
	m.requests.Lock()
	defer m.requests.Unlock()
	if m.mock == nil {
		return pendingReply{}, m.generation
	}
	if m.globalDelay != nil {
		r = r.WithContext(context.WithValue(r.Context(), globalReplyDelayKey{}, m.globalDelay))
	}
	if len(m.assertions) == 0 {
		m.Lock()
		defer m.Unlock()
		m.errors = append(m.errors, m.mock.Execute(w, r)...)
		return pendingReply{}, m.generation
	}

	// While validation reads the body, expose only completed requests to pollers.
	m.Lock()
	snapshot := &mockSnapshot{
		errors:   m.liveErrors(),
		captured: m.mock.CapturedVariables(),
		calls:    make(map[*Definition]int, len(m.assertions)),
	}
	for _, d := range m.assertions {
		snapshot.calls[d] = d.callCount()
	}
	m.inFlight = snapshot
	m.Unlock()

	var reply pendingReply
	var errs []error
	defer func() {
		m.Lock()
		m.errors = append(m.errors, errs...)
		m.inFlight = nil
		m.Unlock()
	}()
	r = r.WithContext(context.WithValue(r.Context(), pendingReplyKey{}, &reply))
	errs = m.mock.Execute(w, r)
	return reply, m.generation
}

func (m *ServiceMock) SetDefinition(newDefinition *Definition) {
	m.requests.Lock()
	defer m.requests.Unlock()
	m.Lock()
	defer m.Unlock()
	m.setDefinition(newDefinition)
}

func (m *ServiceMock) configure(def *Definition, delay replyDelay) {
	m.requests.Lock()
	defer m.requests.Unlock()
	m.Lock()
	defer m.Unlock()
	if def != nil {
		m.setDefinition(def)
	}
	m.globalDelay = delay
}

func (m *ServiceMock) setDefinition(newDefinition *Definition) {
	if newDefinition != nil {
		newDefinition.SetServiceName(m.ServiceName)
	}
	m.generation++
	m.mock = newDefinition
	m.assertions = newDefinition.pendingAssertions()
}

func (m *ServiceMock) ResetDefinition() {
	m.requests.Lock()
	defer m.requests.Unlock()
	m.Lock()
	defer m.Unlock()
	m.generation++
	m.mock = m.defaultDefinition
	m.assertions = m.mock.pendingAssertions()
	m.globalDelay = nil
}

func (m *ServiceMock) ResetRunningContext() {
	m.requests.Lock()
	defer m.requests.Unlock()
	m.Lock()
	defer m.Unlock()
	m.generation++
	m.errors = nil
	m.mock.ResetRunningContext()
}

func (m *ServiceMock) CapturedVariables() map[string]string {
	m.RLock()
	defer m.RUnlock()

	if m.inFlight != nil {
		return maps.Clone(m.inFlight.captured)
	}
	return m.mock.CapturedVariables()
}

func (m *ServiceMock) EndRunningContext() []error {
	m.RLock()
	defer m.RUnlock()

	return m.liveErrors()
}

func (m *ServiceMock) endRunningContext() []error {
	if m.inFlight != nil {
		return slices.Clone(m.inFlight.errors)
	}
	return m.liveErrors()
}

func (m *ServiceMock) liveErrors() []error {
	errs := append(append([]error(nil), m.errors...), m.mock.EndRunningContext()...)
	for i, e := range errs {
		errs[i] = &Error{
			error:       e,
			ServiceName: m.ServiceName,
		}
	}
	return errs
}
