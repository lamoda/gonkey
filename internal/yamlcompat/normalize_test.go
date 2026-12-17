package yamlcompat

import (
	"reflect"
	"testing"
)

func TestNestedMocksMerge(t *testing.T) {
	const cases = `
- &base
  mocks: &baseMocks
    experiments: default
    catalog: default
    search: default
- <<: *base
  mocks: &suggestions
    <<: *baseMocks
    experiments: suggestions
- <<: *base
  mocks:
    <<: *suggestions
    search: custom
`
	var tests []struct {
		Mocks map[string]string
	}
	if err := UnmarshalTestDefinitions([]byte(cases), &tests); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"experiments": "suggestions", "catalog": "default", "search": "custom"}
	if got := tests[2].Mocks; !reflect.DeepEqual(got, want) {
		t.Errorf("mocks = %v, want %v", got, want)
	}
}
