package yaml_file_test

import (
	"encoding/json"
	"testing"

	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
)

func TestJSONBodiesFromFiles(t *testing.T) {
	loader := yaml_file.NewLoader("testdata/json-files")
	tests, err := loader.Load()
	if err != nil {
		t.Fatalf("load scenarios: %v", err)
	}
	if len(tests) != 1 {
		t.Fatalf("expected one scenario, got %d", len(tests))
	}

	var request map[string]any
	if err := json.Unmarshal([]byte(tests[0].GetRequest()), &request); err != nil {
		t.Fatalf("parse request body: %v", err)
	}
	assertAmount(t, request, 1000.01)

	responseBody, ok := tests[0].GetResponse(200)
	if !ok {
		t.Fatal("expected a response for HTTP 200")
	}
	var response map[string]any
	if err := json.Unmarshal([]byte(responseBody), &response); err != nil {
		t.Fatalf("parse response body: %v", err)
	}
	assertAmount(t, response, 1000.01)
}

func assertAmount(t *testing.T, body map[string]any, want float64) {
	t.Helper()
	order, ok := body["order"].([]any)
	if !ok || len(order) != 1 {
		t.Fatalf("expected one order, got %#v", body["order"])
	}
	item, ok := order[0].(map[string]any)
	if !ok {
		t.Fatalf("expected order to be an object, got %#v", order[0])
	}
	if got, ok := item["amount"].(float64); !ok || got != want {
		t.Errorf("order amount = %v, want %v", item["amount"], want)
	}
}
