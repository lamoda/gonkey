package eventually

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestRun(t *testing.T) {
	for _, kind := range []string{"immediate", "later", "timeout", "cancel", "fatal"} {
		t.Run(kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				fatal := errors.New("invalid query")
				calls := 0
				p := Policy{Timeout: 3 * time.Second, Interval: time.Second}
				stats, err := Run(ctx, p, func(context.Context) (error, error) {
					calls++
					switch kind {
					case "immediate":
						return nil, nil
					case "later":
						if calls == 2 {
							return nil, nil
						}
					case "cancel":
						cancel()
					case "fatal":
						return nil, fatal
					}

					return fmt.Errorf("value %d", calls), nil
				})
				switch kind {
				case "immediate":
					if err != nil || calls != 1 {
						t.Fatal(stats, err)
					}
				case "later":
					if err != nil || calls != 2 {
						t.Fatal(stats, err)
					}
				case "cancel":
					if !errors.Is(err, context.Canceled) || calls != 1 {
						t.Fatal(stats, err)
					}
				case "fatal":
					if !errors.Is(err, fatal) || calls != 1 {
						t.Fatal(stats, err)
					}
				case "timeout":
					if !errors.Is(err, context.DeadlineExceeded) || calls != 3 || !strings.Contains(err.Error(), "value 3") || strings.Contains(err.Error(), "value 1") {
						t.Fatal(stats, err)
					}
				}
			})
		})
	}
}

func TestPolicy(t *testing.T) {
	for _, fields := range []map[string]any{{}, {"timeout": "invalid"}, {"timeout": "0s"}, {"timeout": "-1s"}, {"timeout": "1s", "interval": "0s"}, {"timeout": "1s", "interval": "2s"}} {
		if _, err := Parse(fields); err == nil {
			t.Fatal(fields)
		}
	}
	p, err := Parse(map[string]any{"timeout": "5ms"})
	if err != nil || p.Interval != 5*time.Millisecond {
		t.Fatal(p, err)
	}
}

func TestAttemptsNeverOverlap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var starts []time.Duration
		p := Policy{Timeout: time.Second, Interval: 10 * time.Millisecond}
		_, err := Run(t.Context(), p, func(context.Context) (error, error) {
			starts = append(starts, time.Since(start))
			time.Sleep(50 * time.Millisecond)
			if len(starts) == 2 {
				return nil, nil
			}

			return errors.New("pending"), nil
		})
		if err != nil || len(starts) != 2 || starts[0] != 0 || starts[1] != 60*time.Millisecond {
			t.Fatal(starts, err)
		}
	})
}
