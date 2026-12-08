package mocks

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func TestRandomDelayResponse(t *testing.T) {
	for _, tc := range []struct {
		name         string
		distribution map[string]any
		lower, upper time.Duration
	}{
		{
			name:         "uniform",
			distribution: map[string]any{"type": "uniform", "lower": "200ms", "upper": "300ms"},
			lower:        200 * time.Millisecond,
			upper:        300 * time.Millisecond,
		},
		{
			name:         "lognormal",
			distribution: map[string]any{"type": "lognormal", "median": "200ms", "sigma": 0.5, "maxValue": "300ms"},
			upper:        300 * time.Millisecond,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := NewNop("backend")
				testutils.Require(t).NoError(NewLoader(m).Load(map[string]any{
					"backend": map[string]any{
						"strategy":          "randomDelay",
						"delayDistribution": tc.distribution,
						"body":              "response",
						"statusCode":        http.StatusAccepted,
						"headers":           map[string]any{"Content-Type": "text/plain"},
						"calls":             10,
					},
				}))
				samples := make(map[time.Duration]struct{})
				for range 10 {
					response := httptest.NewRecorder()
					start := time.Now()
					m.Service("backend").ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
					elapsed := time.Since(start)
					if elapsed < tc.lower || elapsed > tc.upper {
						t.Fatalf("delay %s is outside [%s, %s]", elapsed, tc.lower, tc.upper)
					}
					samples[elapsed] = struct{}{}
					testutils.Assert(t).Equal(http.StatusAccepted, response.Code)
					testutils.Assert(t).Equal("text/plain", response.Header().Get("Content-Type"))
					testutils.Assert(t).Equal("response", response.Body.String())
				}
				testutils.Assert(t).Greater(len(samples), 1)
				testutils.Assert(t).Empty(m.EndRunningContext())
			})
		})
	}
}

func TestGlobalFixedDelayAndOverrides(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New(
			NewServiceMock("inventory", NewDefinition("$", nil, &nopReply{}, CallsNoConstraint)),
			NewServiceMock("catalog", NewDefinition("$", nil, &nopReply{}, CallsNoConstraint)),
		)
		err := NewLoader(m).LoadWithSettings(map[string]any{
			"catalog": map[string]any{
				"strategy": "uriVary",
				"uris": map[string]any{
					"/default": map[string]any{"strategy": "nop", "calls": 1},
					"/fixed":   map[string]any{"strategy": "delay", "duration": "10ms", "calls": 1},
					"/random": map[string]any{
						"strategy":          "randomDelay",
						"delayDistribution": map[string]any{"type": "uniform", "lower": "20ms", "upper": "20ms"},
						"calls":             1,
					},
				},
			},
		}, map[string]any{"fixedDelay": "150ms"})
		testutils.Require(t).NoError(err)

		for _, tc := range []struct {
			service, path string
			want          time.Duration
		}{
			{"inventory", "/", 150 * time.Millisecond},
			{"catalog", "/default", 150 * time.Millisecond},
			{"catalog", "/fixed", 10 * time.Millisecond},
			{"catalog", "/random", 20 * time.Millisecond},
		} {
			start := time.Now()
			m.Service(tc.service).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tc.path, nil))
			testutils.Assert(t).Equal(tc.want, time.Since(start), "%s%s", tc.service, tc.path)
		}
		testutils.Assert(t).Empty(m.EndRunningContext())
	})
}

func TestGlobalRandomDelayResetsBetweenTests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := New(
			NewServiceMock("inventory", NewDefinition("$", nil, &nopReply{}, CallsNoConstraint)),
			NewServiceMock("catalog", NewDefinition("$", nil, &nopReply{}, CallsNoConstraint)),
		)
		err := NewLoader(m).LoadWithSettings(nil, map[string]any{
			"delayDistribution": map[string]any{"type": "uniform", "lower": "30ms", "upper": "60ms"},
		})
		testutils.Require(t).NoError(err)
		for _, service := range m.mocks {
			start := time.Now()
			service.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
			if elapsed := time.Since(start); elapsed < 30*time.Millisecond || elapsed > 60*time.Millisecond {
				t.Fatalf("%s delay is %s, want [30ms, 60ms]", service.ServiceName, elapsed)
			}
		}
		m.ResetDefinitions()
		m.ResetRunningContext()
		for _, service := range m.mocks {
			start := time.Now()
			service.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
			testutils.Assert(t).Equal(time.Duration(0), time.Since(start))
		}
	})
}

type flushRecorder struct {
	*httptest.ResponseRecorder
	start  time.Time
	bodies []string
	times  []time.Duration
}

func (r *flushRecorder) Flush() {
	r.ResponseRecorder.Flush()
	r.bodies = append(r.bodies, r.Body.String())
	r.times = append(r.times, time.Since(r.start))
}

func TestChunkedDribbleDelay(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		bodies  []string
		times   []time.Duration
	}{
		{
			name:    "full response",
			timeout: time.Second,
			bodies:  []string{"", "abc", "abcde", "abcdefg"},
			times:   []time.Duration{10 * time.Millisecond, 44 * time.Millisecond, 78 * time.Millisecond, 112 * time.Millisecond},
		},
		{
			name:    "timeout while reading body",
			timeout: 60 * time.Millisecond,
			bodies:  []string{"", "abc"},
			times:   []time.Duration{10 * time.Millisecond, 44 * time.Millisecond},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := NewNop("backend")
				err := NewLoader(m).LoadWithSettings(map[string]any{
					"backend": map[string]any{
						"strategy":       "chunkedDribbleDelay",
						"numberOfChunks": 3,
						"totalDuration":  "102ms",
						"body":           "abcdefg",
						"statusCode":     http.StatusCreated,
						"headers":        map[string]any{"X-Test": "stream"},
						"calls":          1,
					},
				}, map[string]any{"fixedDelay": "10ms"})
				testutils.Require(t).NoError(err)
				ctx, cancel := context.WithTimeout(t.Context(), tc.timeout)
				defer cancel()
				response := &flushRecorder{ResponseRecorder: httptest.NewRecorder(), start: time.Now()}
				m.Service("backend").ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

				testutils.Assert(t).Equal(http.StatusCreated, response.Code)
				testutils.Assert(t).Equal("stream", response.Header().Get("X-Test"))
				testutils.Assert(t).Equal(tc.bodies, response.bodies)
				testutils.Assert(t).Equal(tc.times, response.times)
				testutils.Assert(t).Empty(m.EndRunningContext())
			})
		})
	}
}

func TestNetworkDelayRejectsInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings map[string]any
		mock     map[string]any
		want     string
	}{
		{
			name:     "two global delays",
			settings: map[string]any{"fixedDelay": "10ms", "delayDistribution": map[string]any{}},
			want:     "choose either fixedDelay or delayDistribution",
		},
		{
			name:     "reversed uniform bounds",
			settings: map[string]any{"delayDistribution": map[string]any{"type": "uniform", "lower": "20ms", "upper": "10ms"}},
			want:     "`upper`",
		},
		{
			name: "invalid sigma",
			mock: map[string]any{
				"strategy":          "randomDelay",
				"delayDistribution": map[string]any{"type": "lognormal", "median": "20ms", "sigma": -1},
			},
			want: "`sigma`",
		},
		{
			name: "lognormal maximum below median",
			mock: map[string]any{
				"strategy":          "randomDelay",
				"delayDistribution": map[string]any{"type": "lognormal", "median": "20ms", "sigma": 1, "maxValue": "10ms"},
			},
			want: "`maxValue`",
		},
		{
			name: "too many chunks",
			mock: map[string]any{"strategy": "chunkedDribbleDelay", "totalDuration": "1s", "numberOfChunks": 3, "body": "ab"},
			want: "`numberOfChunks`",
		},
		{
			name: "empty chunked body",
			mock: map[string]any{"strategy": "chunkedDribbleDelay", "totalDuration": "1s", "numberOfChunks": 1},
			want: "`body`",
		},
		{
			name: "zero total duration",
			mock: map[string]any{"strategy": "chunkedDribbleDelay", "totalDuration": "0s", "numberOfChunks": 1, "body": "ab"},
			want: "`totalDuration`",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defs := map[string]any{}
			if tc.mock != nil {
				defs["backend"] = tc.mock
			}
			err := NewLoader(NewNop("backend")).LoadWithSettings(defs, tc.settings)
			testutils.Require(t).Error(err)
			testutils.Assert(t).Contains(err.Error(), tc.want)
		})
	}
}
