// Package eventually polls a side-effect-free assertion until its deadline.
package eventually

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Policy defines the total time budget and delay between attempts.
type Policy struct {
	Timeout  time.Duration
	Interval time.Duration
}

// Parse validates configured durations and defaults an omitted interval.
func Parse(fields map[string]any) (*Policy, error) {
	for key := range fields {
		if key != "timeout" && key != "interval" {
			return nil, fmt.Errorf("unknown eventually option %q", key)
		}
	}
	timeout, err := duration("timeout", fields["timeout"])
	if err != nil {
		return nil, err
	}
	interval := min(100*time.Millisecond, timeout)
	if raw, ok := fields["interval"]; ok {
		interval, err = duration("interval", raw)
		if err != nil {
			return nil, err
		}
	}
	if interval > timeout {
		return nil, errors.New("eventually.interval exceeds timeout")
	}

	return &Policy{Timeout: timeout, Interval: interval}, nil
}

func duration(key string, raw any) (time.Duration, error) {
	value, _ := raw.(string)
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("eventually.%s requires a positive duration, got %q", key, value)
	}

	return d, nil
}

// Check returns a retryable mismatch or a terminal execution error.
// Two nil errors indicate success.
type Check func(context.Context) (mismatch, failure error)

// Run executes check immediately, then waits one interval between attempts.
// It returns statistics and, on timeout, the last observed mismatch.
func Run(ctx context.Context, p Policy, check Check) (string, error) {
	if p.Interval <= 0 || p.Interval > p.Timeout {
		return "", errors.New("invalid eventually policy")
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, p.Timeout)
	defer cancel()

	attempts := 0
	var last, reason error
	for {
		if reason = stopped(ctx); reason != nil {
			break
		}
		attempts++
		mismatch, err := check(ctx)
		if mismatch != nil {
			last = mismatch
		}
		if reason = stopped(ctx); reason != nil {
			break
		}
		if err != nil || mismatch == nil {
			reason = err

			break
		}
		timer := time.NewTimer(p.Interval)
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
	stats := fmt.Sprintf("attempts=%d elapsed=%s timeout=%s interval=%s", attempts, time.Since(start), p.Timeout, p.Interval)
	if errors.Is(reason, context.DeadlineExceeded) {
		return stats, errors.Join(reason, last)
	}

	return stats, reason
}

// A timer and the deadline may become ready together. Check the wall clock
// as well as Err so that no attempt starts at or after the deadline.
func stopped(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}

	return nil
}
