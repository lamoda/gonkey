package fixtureengine

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/variables"
)

func writeFixtures(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name+".yaml"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

func TestPlan(t *testing.T) {
	t.Parallel()
	dir := writeFixtures(t, map[string]string{
		"base": `
templates:
  user:
    nested: ["{{$active}}", "{{$n}}", {key: "{{$nothing}}"}]
tables:
  users:
    - $name: user1
      $extend: user
      label: "{{$name}}-{{$n}}"
      token: "{{$token}}"
exports: {key: $user1.pk}`,
		"first": "inherits: [base]",
		"second": `
inherits: [./base.yaml]
tables:
  orders:
    - owner: "{{$key}}"
      other: $user1.pk
      token: "{{$token}}"`,
	})
	for _, name := range []string{"alice", "bob"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			token, err := variables.Generate("$uuid()", nil)
			if err != nil || len(token) != 36 {
				t.Fatalf("UUID: %q %v", token, err)
			}
			vars := variables.New()
			vars.Set("token", token)
			vars.Set("name", name)
			vars.SetValue("active", true)
			vars.SetValue("n", 42)
			vars.SetValue("nothing", nil)
			p, err := Prepare(dir, []string{"first", "second"}, vars)
			if err != nil {
				t.Fatal(err)
			}
			id := json.Number("9007199254740993")
			want := []Row{
				{"nested": []any{true, 42, map[string]any{"key": nil}}, "label": name + "-42", "token": token},
				{"owner": id, "other": id, "token": token},
			}
			calls := 0
			err = p.Run(func(table string, rows []Record) ([]Row, error) {
				if calls >= len(want) || len(rows) != 1 || !reflect.DeepEqual(rows[0].Values, want[calls]) {
					t.Fatalf("unexpected %s: %#v", table, rows)
				}
				calls++

				return []Row{{"pk": id}}, nil
			})
			if err != nil || calls != 2 {
				t.Fatalf("inserts %d: %v", calls, err)
			}
			if _, ok := vars.Get("key"); ok {
				t.Fatal("published before commit")
			}
			p.Publish(vars)
			if got, ok := vars.Get("key"); !ok || got != id {
				t.Fatalf("export: %#v", got)
			}
			if _, ok := vars.Get("user1"); ok {
				t.Fatal("published private record")
			}
		})
	}
}

func TestPlanErrors(t *testing.T) {
	for _, tc := range []struct{ data, want string }{
		{"inherits: [child]", "cyclic inheritance"},
		{`tables: {users: [{id: "{{$missing}}"}]}`, `table users: record 1, field id: variable "missing" is not defined`},
		{`tables: {users: [{id: $x.id}]}`, `record "x" is not defined`},
		{`tables: {users: [{$name: user}]}
exports: {key: $user.pk}`, `field "pk" is not available`},
		{`exports: {taken: $user.pk}`, `cannot export "taken": variable already exists`},
	} {
		vars := variables.New()
		vars.Set("taken", "secret")
		dir := writeFixtures(t, map[string]string{"root": tc.data, "child": "inherits: [root]"})
		p, err := Prepare(dir, []string{"root"}, vars)
		if err == nil {
			err = p.Run(func(string, []Record) ([]Row, error) { return []Row{{}}, nil })
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "root.yaml") || strings.Contains(err.Error(), "secret") {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}
