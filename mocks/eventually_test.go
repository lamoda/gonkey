package mocks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestEventuallyMock(t *testing.T) {
	for _, tc := range []struct {
		name, method, want string
		calls              int
	}{
		{"concurrent", "POST", "", 3}, {"excess", "POST", "too many calls", 4}, {"constraint", "GET", "constraint", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := NewNop("worker")
			def := map[string]any{"strategy": "constant", "body": "{}", "calls": 3, "eventually": map[string]any{"timeout": "1s", "interval": "5ms"}, "requestConstraints": []any{map[string]any{"kind": "methodIsPOST"}}}
			err := NewLoader(m).Load(map[string]any{"worker": map[string]any{"strategy": "uriVary", "uris": map[string]any{"/notify": def}}})
			if err != nil {
				t.Fatal(err)
			}
			server := httptest.NewServer(m.Service("worker"))
			defer server.Close()
			var wg sync.WaitGroup
			for range tc.calls {
				wg.Go(func() {
					if tc.want == "" {
						time.Sleep(25 * time.Millisecond)
					}
					req, err := http.NewRequestWithContext(t.Context(), tc.method, server.URL+"/notify", nil)
					if err != nil {
						t.Error(err)
						return
					}
					resp, err := server.Client().Do(req)
					if err != nil {
						t.Error(err)
						return
					}
					resp.Body.Close()
				})
			}
			defer wg.Wait()
			if tc.want != "" {
				wg.Wait()
			}
			summary, err := m.AwaitCalls(t.Context())
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("got %v", err)
				}
				return
			}
			if err != nil || len(summary) != 1 || len(m.EndRunningContext()) != 0 {
				t.Fatal(summary, err)
			}
			m.Service("worker").ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/notify", nil))
			if len(m.EndRunningContext()) != 1 {
				t.Fatal("late call was missed")
			}
			m.ResetRunningContext()
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := m.AwaitCalls(ctx); err == nil {
				t.Fatal("expected cancellation")
			}
		})
	}
}

func TestAwaitValidatedCallsBeforeDelayedReply(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewNop("worker")
		step := map[string]any{
			"strategy":           "delay",
			"duration":           "1s",
			"calls":              1,
			"eventually":         map[string]any{"timeout": "100ms", "interval": "5ms"},
			"requestConstraints": []any{map[string]any{"kind": "methodIsPOST"}},
			"variablesToSet":     map[string]any{"order": `{{ .request.Query "id" }}`},
		}
		sequence := map[string]any{"strategy": "sequence", "sequence": []any{step, step}}
		match := map[string]any{"strategy": "basedOnRequest", "uris": []any{sequence}}
		root := map[string]any{"strategy": "methodVary", "methods": map[string]any{"POST": match}}
		if err := NewLoader(m).Load(map[string]any{"worker": root}); err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				time.Sleep(10 * time.Millisecond)
				req := httptest.NewRequest(http.MethodPost, "/?id=123", nil)
				m.Service("worker").ServeHTTP(httptest.NewRecorder(), req)
			})
		}
		defer wg.Wait()
		start := time.Now()
		summaries, errs := m.CheckCalls(t.Context())
		if len(errs) != 0 || len(summaries) != 2 || time.Since(start) >= 100*time.Millisecond {
			t.Fatal(summaries, errs, time.Since(start))
		}
		if captured := m.CapturedVariables(); captured["order"] != "123" {
			t.Fatal(captured)
		}
		m.ResetDefinitions()
		m.ResetRunningContext()
		wg.Wait()
		if len(m.EndRunningContext()) != 0 || len(m.CapturedVariables()) != 0 {
			t.Fatal("state leaked into the next scenario")
		}
	})
}

func TestIndependentCallTimeouts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewNop("a", "b")
		def := map[string]any{
			"strategy": "nop", "calls": 1,
			"eventually": map[string]any{"timeout": "100ms", "interval": "10ms"},
		}
		if err := NewLoader(m).Load(map[string]any{"a": def, "b": def}); err != nil {
			t.Fatal(err)
		}
		go func() {
			time.Sleep(150 * time.Millisecond)
			m.Service("b").ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil))
		}()
		summaries, errs := m.CheckCalls(t.Context())
		if len(errs) != 1 || !errors.Is(errs[0], context.DeadlineExceeded) || len(summaries) != 1 {
			t.Fatal(errs, summaries)
		}
		if late := m.LateErrors(errs); len(late) > 0 {
			t.Fatalf("duplicate failure: %v", late)
		}
	})
}
