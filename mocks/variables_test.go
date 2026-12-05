package mocks

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"

	"github.com/lamoda/gonkey/v2/compare"
)

func execDefinition(t *testing.T, def *Definition, method, target, body string) []error {
	t.Helper()

	var bodyReader io.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, target, bodyReader)
	w := httptest.NewRecorder()

	return def.Execute(w, r)
}

func Test_Definition_CaptureVariables(t *testing.T) {
	tests := []struct {
		name     string
		varName  string
		template string
		method   string
		target   string
		body     string
		want     map[string]string
	}{
		{
			name:     "captures field from json body",
			varName:  "userId",
			template: `{{ .request.Json.user.id }}`,
			method:   "POST",
			target:   "/",
			body:     `{"user": {"id": "42"}}`,
			want:     map[string]string{"userId": "42"},
		},
		{
			name:     "captures query parameter",
			varName:  "page",
			template: `{{ .request.Query "page" }}`,
			method:   "GET",
			target:   "/list?page=7",
			body:     "",
			want:     map[string]string{"page": "7"},
		},
		{
			name:     "captures request header",
			varName:  "requestId",
			template: `{{ .request.Header "X-Request-Id" }}`,
			method:   "GET",
			target:   "/",
			body:     "",
			want:     map[string]string{"requestId": "req-1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ext, err := newVariableExtractor(tt.varName, tt.template, "")
			testutils.Require(t).NoError(err)

			def := NewDefinition("$", nil, NewConstantReplyWithCode([]byte("ok"), 200, nil), CallsNoConstraint)
			def.variablesToSet = []*variableExtractor{ext}

			var bodyReader io.Reader
			if tt.body != "" {
				bodyReader = strings.NewReader(tt.body)
			}
			r := httptest.NewRequest(tt.method, tt.target, bodyReader)
			r.Header.Set("X-Request-Id", "req-1")
			w := httptest.NewRecorder()

			errs := def.Execute(w, r)

			testutils.Require(t).Empty(errs)
			testutils.Assert(t).Equal(tt.want, def.CapturedVariables())
		})
	}
}

func Test_Definition_CaptureVariables_FromCall(t *testing.T) {
	tests := []struct {
		name     string
		fromCall string
		want     string
	}{
		{
			name:     "last call wins by default",
			fromCall: "",
			want:     "second",
		},
		{
			name:     "last call wins explicitly",
			fromCall: "last",
			want:     "second",
		},
		{
			name:     "first call wins",
			fromCall: "first",
			want:     "first",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ext, err := newVariableExtractor("val", `{{ .request.Json.val }}`, tt.fromCall)
			testutils.Require(t).NoError(err)

			def := NewDefinition("$", nil, NewConstantReplyWithCode([]byte("ok"), 200, nil), CallsNoConstraint)
			def.variablesToSet = []*variableExtractor{ext}

			errs := execDefinition(t, def, "POST", "/", `{"val": "first"}`)
			testutils.Require(t).Empty(errs)
			errs = execDefinition(t, def, "POST", "/", `{"val": "second"}`)
			testutils.Require(t).Empty(errs)

			testutils.Assert(t).Equal(map[string]string{"val": tt.want}, def.CapturedVariables())
		})
	}
}

func Test_newVariableExtractor_Errors(t *testing.T) {
	tests := []struct {
		name     string
		template string
		fromCall string
	}{
		{
			name:     "empty template",
			template: "",
			fromCall: "",
		},
		{
			name:     "malformed template",
			template: `{{ .request.Json.val `,
			fromCall: "",
		},
		{
			name:     "unknown from_call",
			template: `{{ .request.Json.val }}`,
			fromCall: "second",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newVariableExtractor("val", tt.template, tt.fromCall)
			testutils.Assert(t).Error(err)
		})
	}
}

func Test_Definition_CaptureVariables_MissingJSONFieldFails(t *testing.T) {
	ext, err := newVariableExtractor("val", `{{ .request.Json.missing }}`, "")
	testutils.Require(t).NoError(err)

	def := NewDefinition("$", nil, NewConstantReplyWithCode([]byte("ok"), 200, nil), CallsNoConstraint)
	def.variablesToSet = []*variableExtractor{ext}

	errs := execDefinition(t, def, "POST", "/", `{"val": "first"}`)

	testutils.Require(t).Len(errs, 1)
	testutils.Assert(t).Contains(errs[0].Error(), "val")
	testutils.Assert(t).Empty(def.CapturedVariables())
}

func Test_Definition_CaptureVariables_SkippedWhenConstraintsFail(t *testing.T) {
	constraint, err := newBodyMatchesJSONConstraint(`{"expected": "body"}`, defaultCompareParams())
	testutils.Require(t).NoError(err)

	ext, err := newVariableExtractor("val", `{{ .request.Json.val }}`, "")
	testutils.Require(t).NoError(err)

	def := NewDefinition("$", []verifier{constraint}, NewConstantReplyWithCode([]byte("ok"), 200, nil), CallsNoConstraint)
	def.variablesToSet = []*variableExtractor{ext}

	errs := execDefinition(t, def, "POST", "/", `{"val": "first"}`)

	testutils.Require(t).NotEmpty(errs)
	testutils.Assert(t).Empty(def.CapturedVariables())
}

func Test_Definition_CaptureVariables_BodyStaysReadableForConstraintsAndTemplate(t *testing.T) {
	constraint, err := newBodyMatchesJSONConstraint(`{"val": "first"}`, defaultCompareParams())
	testutils.Require(t).NoError(err)

	replyStrategy, err := newTemplateReply(`{"echo": "{{ .request.Json.val }}"}`, 200, nil)
	testutils.Require(t).NoError(err)

	ext, err := newVariableExtractor("val", `{{ .request.Json.val }}`, "")
	testutils.Require(t).NoError(err)

	def := NewDefinition("$", []verifier{constraint}, replyStrategy, CallsNoConstraint)
	def.variablesToSet = []*variableExtractor{ext}

	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"val": "first"}`))
	w := httptest.NewRecorder()

	errs := def.Execute(w, r)

	testutils.Require(t).Empty(errs)
	testutils.Assert(t).Equal(`{"echo": "first"}`, w.Body.String())
	testutils.Assert(t).Equal(map[string]string{"val": "first"}, def.CapturedVariables())
}

func Test_Definition_ResetRunningContext_ClearsCapturedVariables(t *testing.T) {
	ext, err := newVariableExtractor("val", `{{ .request.Json.val }}`, "")
	testutils.Require(t).NoError(err)

	def := NewDefinition("$", nil, NewConstantReplyWithCode([]byte("ok"), 200, nil), CallsNoConstraint)
	def.variablesToSet = []*variableExtractor{ext}

	errs := execDefinition(t, def, "POST", "/", `{"val": "first"}`)
	testutils.Require(t).Empty(errs)

	def.ResetRunningContext()

	testutils.Assert(t).Empty(def.CapturedVariables())
}

func defaultCompareParams() compare.Params {
	return compare.Params{IgnoreArraysOrdering: true}
}

func execServiceMock(t *testing.T, svc *ServiceMock, body string) []error {
	t.Helper()

	r := httptest.NewRequest("POST", "/", strings.NewReader(body))
	w := httptest.NewRecorder()
	svc.ServeHTTP(w, r)

	return svc.EndRunningContext()
}

func loadTestDefinition(t *testing.T, rawDef map[string]any) *Definition {
	t.Helper()

	def, err := NewLoader(NewNop("service")).loadDefinition("$", rawDef)
	testutils.Require(t).NoError(err)

	return def
}

func Test_Definition_CapturedVariables_UriVary(t *testing.T) {
	def := loadTestDefinition(t, map[string]any{
		"strategy": "uriVary",
		"uris": map[string]any{
			"/users": map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"userId": `{{ .request.Json.id }}`,
				},
			},
			"/orders": map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"orderId": `{{ .request.Json.id }}`,
				},
			},
		},
	})

	errs := execDefinition(t, def, "POST", "/users", `{"id": "u1"}`)
	testutils.Require(t).Empty(errs)
	errs = execDefinition(t, def, "POST", "/orders", `{"id": "o1"}`)
	testutils.Require(t).Empty(errs)

	testutils.Assert(t).Equal(map[string]string{"userId": "u1", "orderId": "o1"}, def.CapturedVariables())
}

func Test_Definition_CapturedVariables_MethodVary(t *testing.T) {
	def := loadTestDefinition(t, map[string]any{
		"strategy": "methodVary",
		"methods": map[string]any{
			"POST": map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"created": `{{ .request.Json.id }}`,
				},
			},
		},
	})

	errs := execDefinition(t, def, "POST", "/", `{"id": "c1"}`)
	testutils.Require(t).Empty(errs)

	testutils.Assert(t).Equal(map[string]string{"created": "c1"}, def.CapturedVariables())
}

func Test_Definition_CapturedVariables_Sequence(t *testing.T) {
	def := loadTestDefinition(t, map[string]any{
		"strategy": "sequence",
		"sequence": []any{
			map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"firstCall": `{{ .request.Json.id }}`,
				},
			},
			map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"secondCall": `{{ .request.Json.id }}`,
				},
			},
		},
	})

	errs := execDefinition(t, def, "POST", "/", `{"id": "1"}`)
	testutils.Require(t).Empty(errs)
	errs = execDefinition(t, def, "POST", "/", `{"id": "2"}`)
	testutils.Require(t).Empty(errs)

	testutils.Assert(t).Equal(map[string]string{"firstCall": "1", "secondCall": "2"}, def.CapturedVariables())
}

func Test_Definition_CapturedVariables_BasedOnRequest(t *testing.T) {
	def := loadTestDefinition(t, map[string]any{
		"strategy": "basedOnRequest",
		"uris": []any{
			map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"requestConstraints": []any{
					map[string]any{
						"kind":          "queryMatches",
						"expectedQuery": "kind=user",
					},
				},
				"variablesToSet": map[string]any{
					"userId": `{{ .request.Json.id }}`,
				},
			},
			map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"requestConstraints": []any{
					map[string]any{
						"kind":          "queryMatches",
						"expectedQuery": "kind=order",
					},
				},
				"variablesToSet": map[string]any{
					"orderId": `{{ .request.Json.id }}`,
				},
			},
		},
	})

	errs := execDefinition(t, def, "POST", "/?kind=user", `{"id": "u1"}`)
	testutils.Require(t).Empty(errs)
	errs = execDefinition(t, def, "POST", "/?kind=order", `{"id": "o1"}`)
	testutils.Require(t).Empty(errs)

	testutils.Assert(t).Equal(map[string]string{"userId": "u1", "orderId": "o1"}, def.CapturedVariables())
}

func Test_Mocks_CapturedVariables_AggregatesServices(t *testing.T) {
	m := NewNop("users", "orders")
	loader := NewLoader(m)
	err := loader.Load(map[string]any{
		"users": map[string]any{
			"strategy": "constant",
			"body":     "ok",
			"variablesToSet": map[string]any{
				"userId": `{{ .request.Json.id }}`,
			},
		},
		"orders": map[string]any{
			"strategy": "constant",
			"body":     "ok",
			"variablesToSet": map[string]any{
				"orderId": `{{ .request.Json.id }}`,
			},
		},
	})
	testutils.Require(t).NoError(err)

	errs := execServiceMock(t, m.Service("users"), `{"id": "u1"}`)
	testutils.Require(t).Empty(errs)
	errs = execServiceMock(t, m.Service("orders"), `{"id": "o1"}`)
	testutils.Require(t).Empty(errs)

	testutils.Assert(t).Equal(map[string]string{"userId": "u1", "orderId": "o1"}, m.CapturedVariables())
}
