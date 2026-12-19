package mocks

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"sync"

	"github.com/lamoda/gonkey/v2/internal/eventually"
)

const CallsNoConstraint = -1

type Definition struct {
	strategyName       string
	policy             *eventually.Policy
	path               string
	requestConstraints []verifier
	replyStrategy      ReplyStrategy
	variablesToSet     []*variableExtractor
	serviceName        string // Optional: set by ServiceMock for better error messages
	sync.Mutex
	calls           int
	callsConstraint int
	captured        map[string]string
}

func NewDefinition(path string, constraints []verifier, strategy ReplyStrategy, callsConstraint int) *Definition {
	return &Definition{
		path:               path,
		requestConstraints: constraints,
		replyStrategy:      strategy,
		callsConstraint:    callsConstraint,
	}
}

func (d *Definition) SetServiceName(serviceName string) {
	d.serviceName = serviceName
}

func (d *Definition) Execute(w http.ResponseWriter, r *http.Request) []error {
	d.Lock()
	d.calls++
	d.Unlock()
	var errors []error
	if len(d.requestConstraints) > 0 {
		requestDump, err := httputil.DumpRequest(r, true)
		if err != nil {
			fmt.Printf("Gonkey internal error: %s\n", err)
		}

		for _, c := range d.requestConstraints {
			errs := c.Verify(r)
			for _, e := range errs {
				errors = append(errors, &RequestConstraintError{
					error:       e,
					Constraint:  c,
					RequestDump: requestDump,
					Endpoint:    d.path,
				})
			}
		}
	}
	if ow, ok := w.(*observedWriter); ok {
		ow.selected(d)
		ow.constraints += len(d.requestConstraints)
		ow.failed = ow.failed || len(errors) > 0
	}
	// capture variables only from requests that passed the constraints
	if len(errors) == 0 {
		errors = append(errors, d.captureVariables(r)...)
	}
	if d.replyStrategy != nil {
		errors = append(errors, d.handleReply(w, r)...)
	}
	return errors
}

func (d *Definition) ResetRunningContext() {
	if s, ok := d.replyStrategy.(contextAwareStrategy); ok {
		s.ResetRunningContext()
	}
	d.Lock()
	d.calls = 0
	d.captured = nil
	d.Unlock()
}

func (d *Definition) EndRunningContext() []error {
	d.Lock()
	defer d.Unlock()
	var errs []error
	if s, ok := d.replyStrategy.(contextAwareStrategy); ok {
		errs = s.EndRunningContext()
	}
	if d.callsConstraint != CallsNoConstraint && d.calls != d.callsConstraint {
		errs = append(errs, &CallsMismatchError{
			Path:        d.path,
			Expected:    d.callsConstraint,
			Actual:      d.calls,
			ServiceName: d.serviceName,
		})
	}
	return errs
}

func verifyRequestConstraints(requestConstraints []verifier, r *http.Request, endpoint string) []error {
	var errors []error
	if len(requestConstraints) > 0 {
		requestDump, err := httputil.DumpRequest(r, true)
		if err != nil {
			requestDump = []byte(fmt.Sprintf("failed to dump request: %s", err))
		}
		for _, c := range requestConstraints {
			errs := c.Verify(r)
			for _, e := range errs {
				errors = append(errors, &RequestConstraintError{
					error:       e,
					Constraint:  c,
					RequestDump: requestDump,
					Endpoint:    endpoint,
				})
			}
		}
	}
	return errors
}
func (d *Definition) ExecuteWithoutVerifying(w http.ResponseWriter, r *http.Request) []error {
	d.Lock()
	d.calls++
	d.Unlock()
	if ow, ok := w.(*observedWriter); ok {
		ow.selected(d)
		ow.constraints += len(d.requestConstraints)
	}
	// constraints are already verified by the caller
	errors := d.captureVariables(r)
	if d.replyStrategy != nil {
		return append(errors, d.handleReply(w, r)...)
	}
	return append(errors, fmt.Errorf("reply strategy undefined"))
}

type pendingReplyKey struct{}
type pendingReply struct {
	send func() []error
}

func (d *Definition) handleReply(w http.ResponseWriter, r *http.Request) []error {
	// Composite strategies must select and validate their children first.
	switch d.replyStrategy.(type) {
	case *uriVaryReply, *methodVaryReply, *sequentialReply, *basedOnRequestReply:
		return d.replyStrategy.HandleRequest(w, r)
	}
	if pending, ok := r.Context().Value(pendingReplyKey{}).(*pendingReply); ok {
		pending.send = func() []error { return d.sendReply(w, r) }
		return nil
	}
	return d.sendReply(w, r)
}

func (d *Definition) sendReply(w http.ResponseWriter, r *http.Request) []error {
	_, delayed := d.replyStrategy.(*delayedReply)
	if delay, ok := r.Context().Value(globalReplyDelayKey{}).(replyDelay); ok && !delayed {
		if !waitForReply(r.Context(), delay()) {
			return nil
		}
	}
	return d.replyStrategy.HandleRequest(w, r)
}
