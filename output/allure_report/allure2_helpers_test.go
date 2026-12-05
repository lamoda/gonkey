package allure_report

import (
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func TestFormatMockBrief(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		info mockInfo
		want string
	}{
		{
			name: "happy path",
			info: mockInfo{
				ServiceName:   "PaymentService",
				Strategy:      "constant",
				EndpointCount: 1,
			},
			want: "PaymentService (constant)",
		},
		{
			name: "return strategy with endpoints count for uriVary",
			info: mockInfo{
				ServiceName:   "OrderService",
				Strategy:      "uriVary",
				EndpointCount: 3,
			},
			want: "OrderService (uriVary, 3 endpoints)",
		},
		{
			name: "return strategy without count when uriVary has no endpoints",
			info: mockInfo{
				ServiceName:   "OrderService",
				Strategy:      "uriVary",
				EndpointCount: 0,
			},
			want: "OrderService (uriVary)",
		},
		{
			name: "return strategy with methods count for methodVary",
			info: mockInfo{
				ServiceName:   "ApiGateway",
				Strategy:      "methodVary",
				EndpointCount: 2,
			},
			want: "ApiGateway (methodVary, 2 methods)",
		},
		{
			name: "return strategy with steps count for sequence",
			info: mockInfo{
				ServiceName: "NotificationService",
				Strategy:    "sequence",
				StepsCount:  5,
			},
			want: "NotificationService (sequence, 5 steps)",
		},
		{
			name: "return strategy without count when sequence has no steps",
			info: mockInfo{
				ServiceName: "NotificationService",
				Strategy:    "sequence",
				StepsCount:  0,
			},
			want: "NotificationService (sequence)",
		},
		{
			name: "return strategy with cases count for basedOnRequest",
			info: mockInfo{
				ServiceName:   "RouterService",
				Strategy:      "basedOnRequest",
				EndpointCount: 4,
			},
			want: "RouterService (basedOnRequest, 4 cases)",
		},
		{
			name: "return only strategy for nop",
			info: mockInfo{
				ServiceName: "IgnoredService",
				Strategy:    "nop",
			},
			want: "IgnoredService (nop)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := formatMockBrief(tt.info)
			testutils.Assert(t).Equal(tt.want, got)
		})
	}
}

func TestExtractMocksInfo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		mocks map[string]any
		want  []mockInfo
	}{
		{
			name:  "return nil for empty mocks",
			mocks: nil,
			want:  nil,
		},
		{
			name: "happy path",
			mocks: map[string]any{
				"service1": map[any]any{
					"strategy": "constant",
					"path":     "/api/test",
				},
			},
			want: []mockInfo{
				{
					ServiceName:   "service1",
					Strategy:      "constant",
					Endpoints:     []string{"/api/test"},
					EndpointCount: 1,
				},
			},
		},
		{
			name: "extract steps count for sequence strategy",
			mocks: map[string]any{
				"seqService": map[any]any{
					"strategy": "sequence",
					"sequence": []any{
						map[any]any{"body": "{}"},
						map[any]any{"body": "{}"},
						map[any]any{"body": "{}"},
					},
				},
			},
			want: []mockInfo{
				{
					ServiceName:   "seqService",
					Strategy:      "sequence",
					Endpoints:     []string{"step 0", "step 1", "step 2"},
					EndpointCount: 3,
					StepsCount:    3,
				},
			},
		},
		{
			name: "extract endpoints for uriVary strategy",
			mocks: map[string]any{
				"multiService": map[any]any{
					"strategy": "uriVary",
					"uris": map[any]any{
						"/api/users":  map[any]any{},
						"/api/orders": map[any]any{},
					},
				},
			},
			want: []mockInfo{
				{
					ServiceName:   "multiService",
					Strategy:      "uriVary",
					Endpoints:     []string{"/api/orders", "/api/users"},
					EndpointCount: 2,
				},
			},
		},
		{
			name: "sort services alphabetically",
			mocks: map[string]any{
				"zService": map[any]any{
					"strategy": "constant",
				},
				"aService": map[any]any{
					"strategy": "template",
				},
			},
			want: []mockInfo{
				{
					ServiceName:   "aService",
					Strategy:      "template",
					Endpoints:     []string{"/"},
					EndpointCount: 1,
				},
				{
					ServiceName:   "zService",
					Strategy:      "constant",
					Endpoints:     []string{"/"},
					EndpointCount: 1,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := extractMocksInfo(tt.mocks)
			testutils.Assert(t).Equal(tt.want, got)
		})
	}
}

func TestExtractEndpoints(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		strategy string
		def      map[any]any
		want     []string
	}{
		{
			name:     "happy path",
			strategy: "constant",
			def:      map[any]any{"path": "/api/users"},
			want:     []string{"/api/users"},
		},
		{
			name:     "return root path when constant has no path",
			strategy: "constant",
			def:      map[any]any{},
			want:     []string{"/"},
		},
		{
			name:     "return filename for file strategy",
			strategy: "file",
			def:      map[any]any{"filename": "/path/to/response.json"},
			want:     []string{"file: response.json"},
		},
		{
			name:     "return dash for nop strategy",
			strategy: "nop",
			def:      map[any]any{},
			want:     []string{"-"},
		},
		{
			name:     "return dash for dropRequest strategy",
			strategy: "dropRequest",
			def:      map[any]any{},
			want:     []string{"-"},
		},
		{
			name:     "return methods for methodVary strategy",
			strategy: "methodVary",
			def: map[any]any{
				"methods": map[any]any{
					"GET":  map[any]any{},
					"POST": map[any]any{},
				},
			},
			want: []string{"GET", "POST"},
		},
		{
			name:     "return uris without basePath for uriVary strategy",
			strategy: "uriVary",
			def: map[any]any{
				"basePath": "/api/v1",
				"uris": map[any]any{
					"/users":  map[any]any{},
					"/orders": map[any]any{},
				},
			},
			want: []string{"/orders", "/users"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := extractEndpoints(tt.strategy, tt.def)
			testutils.Assert(t).Equal(tt.want, got)
		})
	}
}
