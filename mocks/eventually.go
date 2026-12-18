package mocks

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/lamoda/gonkey/v2/internal/eventually"
)

func (d *Definition) pendingAssertions() []*Definition {
	if d == nil {
		return nil
	}
	var defs, children []*Definition
	if d.policy != nil {
		defs = append(defs, d)
	}
	switch s := d.replyStrategy.(type) {
	case *uriVaryReply:
		for _, k := range slices.Sorted(maps.Keys(s.variants)) {
			children = append(children, s.variants[k])
		}
	case *methodVaryReply:
		for _, k := range slices.Sorted(maps.Keys(s.variants)) {
			children = append(children, s.variants[k])
		}
	case *basedOnRequestReply:
		children = s.variants
	case *sequentialReply:
		children = s.sequence
	}
	for _, child := range children {
		defs = append(defs, child.pendingAssertions()...)
	}
	return defs
}

// AwaitCalls waits for all configured counts without consuming request history.
func (m *Mocks) AwaitCalls(ctx context.Context) ([]string, error) {
	summaries, failures := m.awaitCalls(ctx)
	return summaries, errors.Join(failures...)
}

func (m *Mocks) awaitCalls(ctx context.Context) (summaries []string, failures []error) {
	for _, name := range slices.Sorted(maps.Keys(m.mocks)) {
		service := m.mocks[name]
		service.RLock()
		defs := service.assertions
		service.RUnlock()
		for _, d := range defs {
			summary, err := service.awaitCalls(ctx, d)
			if err == nil {
				summaries = append(summaries, summary)
				continue
			}
			failures = append(failures, &Error{ServiceName: name, error: fmt.Errorf("%s: %w", summary, err)})
			if ctx.Err() != nil {
				return summaries, failures
			}
			// A local timeout does not consume the next definition's budget.
			if !errors.Is(err, context.DeadlineExceeded) {
				break
			}
		}
	}
	return summaries, failures
}

func (s *ServiceMock) awaitCalls(ctx context.Context, d *Definition) (string, error) {
	var actual int
	stats, err := eventually.Run(ctx, *d.policy, func(context.Context) (error, error) {
		s.RLock()
		defer s.RUnlock()
		if s.inFlight != nil {
			actual = s.inFlight.calls[d]
		} else {
			actual = d.callCount()
		}
		if len(s.errors) > 0 {
			return nil, errors.Join(s.errors...)
		}
		if actual == d.callsConstraint {
			return nil, nil
		}
		mismatch := &CallsMismatchError{
			Path: d.path, ServiceName: s.ServiceName,
			Expected: d.callsConstraint, Actual: actual,
		}
		if actual > d.callsConstraint {
			return nil, fmt.Errorf("too many calls: %w", mismatch)
		}
		return mismatch, nil
	})
	summary := fmt.Sprintf("Mock assertion %s %s expected calls=%d actual calls=%d %s",
		s.ServiceName, d.path, d.callsConstraint, actual, stats)
	return summary, err
}

func (m *Mocks) HasEventually() bool {
	for _, s := range m.mocks {
		s.RLock()
		defs := s.assertions
		s.RUnlock()
		if len(defs) > 0 {
			return true
		}
	}
	return false
}

// ImmediateErrors validates synchronous counts at the original check point.
func (m *Mocks) ImmediateErrors() []error {
	var failures []error
	for _, s := range m.mocks {
		s.RLock()
		pending := map[string]bool{}
		for _, d := range s.assertions {
			pending[d.path] = true
		}
		for _, err := range s.endRunningContext() {
			var calls *CallsMismatchError
			if errors.As(err, &calls) && pending[calls.Path] {
				continue
			}
			failures = append(failures, err)
		}
		s.RUnlock()
	}
	return failures
}

func (d *Definition) callCount() int {
	d.Lock()
	defer d.Unlock()
	return d.calls
}

// CheckCalls records synchronous count failures before waiting on any service.
func (m *Mocks) CheckCalls(ctx context.Context) ([]string, []error) {
	initial := m.ImmediateErrors()
	summaries, failures := m.awaitCalls(ctx)
	return summaries, append(failures, unreported(initial, failures)...)
}

// LateErrors reports new violations observed while the other assertions ran.
func (m *Mocks) LateErrors(previous []error) []error {
	return unreported(m.EndRunningContext(), previous)
}

func unreported(current, previous []error) []error {
	return slices.DeleteFunc(current, func(err error) bool {
		mock, ok := errors.AsType[*Error](err)
		if !ok {
			return false
		}
		for _, prior := range previous {
			other, ok := errors.AsType[*Error](prior)
			if !ok || other.ServiceName != mock.ServiceName {
				continue
			}
			// Validation errors are retained by identity. Count failures are
			// reconstructed on every observation and can change between checks.
			if errors.Is(other, mock.error) {
				return true
			}
			a, aOK := errors.AsType[*CallsMismatchError](mock)
			b, bOK := errors.AsType[*CallsMismatchError](other)
			if aOK && bOK && a.Path == b.Path && a.Actual == b.Actual && a.Expected == b.Expected {
				return true
			}
		}
		return false
	})
}
