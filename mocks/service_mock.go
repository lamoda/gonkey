package mocks

import (
	"context"
	"net"
	"net/http"
	"sync"
)

type ServiceMock struct {
	server            *http.Server
	listener          net.Listener
	mock              *Definition
	defaultDefinition *Definition
	globalDelay       replyDelay
	sync.RWMutex
	errors []error

	ServiceName string
}

func NewServiceMock(serviceName string, mock *Definition) *ServiceMock {
	if mock != nil {
		mock.SetServiceName(serviceName)
	}
	return &ServiceMock{
		mock:              mock,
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
	m.Lock()
	defer m.Unlock()

	if m.mock != nil {
		if m.globalDelay != nil {
			r = r.WithContext(context.WithValue(r.Context(), globalReplyDelayKey{}, m.globalDelay))
		}
		errs := m.mock.Execute(w, r)
		m.errors = append(m.errors, errs...)
	}
}

func (m *ServiceMock) SetDefinition(newDefinition *Definition) {
	m.Lock()
	defer m.Unlock()
	m.setDefinition(newDefinition)
}

func (m *ServiceMock) configure(def *Definition, delay replyDelay) {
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
	m.mock = newDefinition
}

func (m *ServiceMock) ResetDefinition() {
	m.Lock()
	defer m.Unlock()
	m.mock = m.defaultDefinition
	m.globalDelay = nil
}

func (m *ServiceMock) ResetRunningContext() {
	m.Lock()
	defer m.Unlock()
	m.errors = nil
	m.mock.ResetRunningContext()
}

func (m *ServiceMock) CapturedVariables() map[string]string {
	m.RLock()
	defer m.RUnlock()

	return m.mock.CapturedVariables()
}

func (m *ServiceMock) EndRunningContext() []error {
	m.RLock()
	defer m.RUnlock()

	errs := append(m.errors, m.mock.EndRunningContext()...)
	for i, e := range errs {
		errs[i] = &Error{
			error:       e,
			ServiceName: m.ServiceName,
		}
	}
	return errs
}
