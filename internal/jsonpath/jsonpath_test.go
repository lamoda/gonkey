package jsonpath

import "testing"

func TestGetMany(t *testing.T) {
	data := []byte(`{"author":{"name":"Ada","active":true,"missingValue":null,"items":[{"id":7},"text"]},"ratio":1.25,"quoted":"{\"x\":1}"}`)
	tests := []struct {
		path      string
		want      string
		wantExist bool
	}{
		{path: "author.name", want: "Ada", wantExist: true},
		{path: "author.active", want: "true", wantExist: true},
		{path: "author.missingValue", want: "", wantExist: true},
		{path: "author.items.0.id", want: "7", wantExist: true},
		{path: "author.items.1", want: "text", wantExist: true},
		{path: "author.items", want: `[{"id":7},"text"]`, wantExist: true},
		{path: "ratio", want: "1.25", wantExist: true},
		{path: "quoted", want: `{"x":1}`, wantExist: true},
		{path: "author.unknown", wantExist: false},
		{path: "author.items.2", wantExist: false},
	}

	paths := make([]string, len(tests))
	for i, test := range tests {
		paths[i] = test.path
	}

	results := GetMany(data, paths...)
	for i, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			if got := results[i].Exists(); got != test.wantExist {
				t.Errorf("Exists() = %t, want %t", got, test.wantExist)
			}
			if got := results[i].String(); got != test.want {
				t.Errorf("String() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestGetInvalidJSON(t *testing.T) {
	result := Get([]byte(`{"field":`), "field")
	if result.Exists() {
		t.Fatal("Exists() = true for invalid JSON, want false")
	}
}

func TestGetRoot(t *testing.T) {
	data := []byte(` {"field": "value"} `)
	result := Get(data, "")
	if !result.Exists() {
		t.Fatal("Exists() = false for root path, want true")
	}
	if got, want := result.String(), `{"field": "value"}`; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
