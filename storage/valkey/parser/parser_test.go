package parser

import "testing"

func TestParseValkeyExample(t *testing.T) {
	parser := New([]string{"../testdata"})
	if _, err := parser.ParseFiles(NewContext(), []string{"valkey_example"}); err != nil {
		t.Fatal(err)
	}
}
