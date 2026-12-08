package mocks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"go.yaml.in/yaml/v4"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func TestDelaySendsResponseAfterConfiguredDuration(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		loader := NewLoader(NewNop("backend"))
		def, err := loader.loadDefinition("$", map[string]any{
			"strategy":   "delay",
			"duration":   "250ms",
			"statusCode": http.StatusServiceUnavailable,
			"headers":    map[string]any{"Content-Type": "application/json"},
			"body":       `{"status":"unavailable"}`,
		})
		testutils.Require(t).NoError(err)
		response := httptest.NewRecorder()
		response.Code = 0
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		var mockErrors []error
		go func() { mockErrors = def.Execute(response, request) }()
		synctest.Wait()

		time.Sleep(249 * time.Millisecond)
		synctest.Wait()
		testutils.Assert(t).Equal(0, response.Code)
		testutils.Assert(t).Empty(response.Header())
		testutils.Assert(t).Empty(response.Body.String())

		time.Sleep(time.Millisecond)
		synctest.Wait()
		testutils.Assert(t).Empty(mockErrors)
		testutils.Assert(t).Equal(http.StatusServiceUnavailable, response.Code)
		testutils.Assert(t).Equal("application/json", response.Header().Get("Content-Type"))
		testutils.Assert(t).Equal(`{"status":"unavailable"}`, response.Body.String())
	})
}

func TestDelayCausesHTTPClientTimeout(t *testing.T) {
	var config struct {
		Mocks map[string]any `yaml:"mocks"`
	}
	testutils.Require(t).NoError(yaml.Unmarshal([]byte(`
mocks:
  backend:
    strategy: delay
    duration: 2s
    calls: 1
`), &config))
	m := NewNop("backend")
	testutils.Require(t).NoError(NewLoader(m).Load(config.Mocks))
	server := httptest.NewServer(m.Service("backend"))
	defer server.Close()
	client := server.Client()
	client.Transport.(*http.Transport).ResponseHeaderTimeout = 200 * time.Millisecond

	response, err := client.Get(server.URL)
	if err == nil {
		response.Body.Close()
		t.Fatalf("expected a client timeout, got HTTP %d", response.StatusCode)
	}
	testutils.Assert(t).True(errors.Is(err, context.DeadlineExceeded), "got %v", err)
	testutils.Assert(t).Empty(m.EndRunningContext())
}

func TestDelayStopsWaitingWhenRequestIsCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		loader := NewLoader(NewNop("backend"))
		def, err := loader.loadDefinition("$", map[string]any{
			"strategy": "delay",
			"duration": "2s",
			"body":     "late response",
			"calls":    1,
		})
		testutils.Require(t).NoError(err)
		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		response := httptest.NewRecorder()
		response.Code = 0

		started := time.Now()
		testutils.Assert(t).Empty(def.Execute(response, request))
		testutils.Assert(t).Equal(100*time.Millisecond, time.Since(started))
		testutils.Assert(t).Equal(0, response.Code)
		testutils.Assert(t).Empty(response.Body.String())
		testutils.Assert(t).Empty(def.EndRunningContext())
	})
}

func TestDelayOnlyAppliesToItsSequenceStep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		loader := NewLoader(NewNop("backend"))
		def, err := loader.loadDefinition("$", map[string]any{
			"strategy": "sequence",
			"sequence": []any{
				map[string]any{"strategy": "delay", "duration": "2s", "calls": 1},
				map[string]any{"strategy": "constant", "body": "retry succeeded", "calls": 1},
			},
		})
		testutils.Require(t).NoError(err)

		first := httptest.NewRecorder()
		started := time.Now()
		testutils.Assert(t).Empty(def.Execute(first, httptest.NewRequest(http.MethodGet, "/", nil)))
		testutils.Assert(t).Equal(2*time.Second, time.Since(started))
		testutils.Assert(t).Equal(http.StatusOK, first.Code)
		testutils.Assert(t).Empty(first.Body.String())

		second := httptest.NewRecorder()
		started = time.Now()
		testutils.Assert(t).Empty(def.Execute(second, httptest.NewRequest(http.MethodGet, "/", nil)))
		testutils.Assert(t).Equal(time.Duration(0), time.Since(started))
		testutils.Assert(t).Equal("retry succeeded", second.Body.String())
		testutils.Assert(t).Empty(def.EndRunningContext())
	})
}

func TestDelayRejectsInvalidDuration(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fields map[string]any
	}{
		{name: "missing"},
		{name: "number", fields: map[string]any{"duration": 2}},
		{name: "unitless", fields: map[string]any{"duration": "2"}},
		{name: "zero", fields: map[string]any{"duration": "0s"}},
		{name: "negative", fields: map[string]any{"duration": "-2s"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loader := NewLoader(NewNop("backend"))
			rawDef := map[string]any{"strategy": "delay"}
			for key, value := range tc.fields {
				rawDef[key] = value
			}
			_, err := loader.loadDefinition("$", rawDef)
			testutils.Require(t).Error(err)
			testutils.Assert(t).Contains(err.Error(), "`duration`")
		})
	}
}
