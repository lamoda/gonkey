package mocks

import (
	"testing"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func Test_Loader_LoadDefinition_VariablesToSet(t *testing.T) {
	tests := []struct {
		name           string
		rawDef         map[string]any
		wantExtractors map[string]string // name -> fromCall
	}{
		{
			name: "short form",
			rawDef: map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"userId": `{{ .request.Json.user.id }}`,
				},
			},
			wantExtractors: map[string]string{"userId": fromCallLast},
		},
		{
			name: "full form with fromCall",
			rawDef: map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"userId": map[string]any{
						"template": `{{ .request.Json.user.id }}`,
						"fromCall": "first",
					},
				},
			},
			wantExtractors: map[string]string{"userId": fromCallFirst},
		},
		{
			name: "full form defaults to last",
			rawDef: map[string]any{
				"strategy": "constant",
				"body":     "ok",
				"variablesToSet": map[string]any{
					"userId": map[string]any{
						"template": `{{ .request.Json.user.id }}`,
					},
				},
			},
			wantExtractors: map[string]string{"userId": fromCallLast},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loader := NewLoader(NewNop("service"))

			def, err := loader.loadDefinition("$", tt.rawDef)

			testutils.Require(t).NoError(err)
			got := map[string]string{}
			for _, e := range def.variablesToSet {
				got[e.name] = e.fromCall
			}
			testutils.Assert(t).Equal(tt.wantExtractors, got)
		})
	}
}

func Test_Loader_LoadDefinition_VariablesToSet_Errors(t *testing.T) {
	tests := []struct {
		name            string
		variablesToSet  any
		wantErrContains string
	}{
		{
			name:            "not a map",
			variablesToSet:  []any{"userId"},
			wantErrContains: "`variablesToSet` requires map",
		},
		{
			name: "unknown fromCall",
			variablesToSet: map[string]any{
				"userId": map[string]any{
					"template": `{{ .request.Json.user.id }}`,
					"fromCall": "second",
				},
			},
			wantErrContains: "fromCall",
		},
		{
			name: "full form without template",
			variablesToSet: map[string]any{
				"userId": map[string]any{
					"fromCall": "first",
				},
			},
			wantErrContains: "template",
		},
		{
			name: "full form with unexpected key",
			variablesToSet: map[string]any{
				"userId": map[string]any{
					"template": `{{ .request.Json.user.id }}`,
					"calls":    1,
				},
			},
			wantErrContains: "unexpected key",
		},
		{
			name: "malformed template",
			variablesToSet: map[string]any{
				"userId": `{{ .request.Json.user.id `,
			},
			wantErrContains: "template",
		},
		{
			name: "value is neither string nor map",
			variablesToSet: map[string]any{
				"userId": 42,
			},
			wantErrContains: "userId",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loader := NewLoader(NewNop("service"))
			rawDef := map[string]any{
				"strategy":       "constant",
				"body":           "ok",
				"variablesToSet": tt.variablesToSet,
			}

			_, err := loader.loadDefinition("$", rawDef)

			testutils.Require(t).Error(err)
			testutils.Assert(t).Contains(err.Error(), tt.wantErrContains)
		})
	}
}
