package fixtureengine

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"

	"github.com/lamoda/gonkey/v2/variables"
)

// Record separates storage fields from fixture metadata.
type Record struct {
	Name   string
	Values Row
}

var exportName = regexp.MustCompile(`^\w+$`)

// Insert returns one result per input row, in insertion order.
type Insert func(string, []Record) ([]Row, error)

func (p *Plan) Run(insert Insert) error {
	for _, doc := range p.files {
		for _, b := range doc.tables {
			if len(b.rows) == 0 {
				continue
			}
			if err := p.load(b, insert); err != nil {
				return fmt.Errorf("fixture %s: table %s: %w", doc.path, b.name, err)
			}
		}
		for _, entry := range doc.exports {
			name, ok := entry.Key.(string)
			if !ok || !exportName.MatchString(name) {
				return fmt.Errorf("fixture %s: invalid export name %q", doc.path, entry.Key)
			}
			ref, ok := entry.Value.(string)
			if !ok {
				return fmt.Errorf("fixture %s: cannot export %q: expected $record.field", doc.path, name)
			}
			if _, exists := p.vars.Get(name); exists {
				return fmt.Errorf("fixture %s: cannot export %q: variable already exists in test context", doc.path, name)
			}
			value, err := p.resolveFieldReference(p.refsInserted, ref)
			if err != nil {
				return fmt.Errorf("fixture %s: cannot export %q: %w", doc.path, name, err)
			}
			p.vars.SetValue(name, value)
		}
	}

	return nil
}

// Publish makes staged exports visible only after a successful commit.
func (p *Plan) Publish(vars *variables.Variables) { vars.Merge(p.vars) }

func (p *Plan) load(b batch, insert Insert) error {
	prepared := make([]Record, len(b.rows))
	for i, raw := range b.rows {
		if base, ok := raw["$extend"]; ok {
			name, ok := base.(string)
			if !ok {
				return fmt.Errorf("record %d: expected template name", i+1)
			}
			def, err := p.resolveReference(p.refsDefinition, name)
			if err != nil {
				return fmt.Errorf("record %d: %w", i+1, err)
			}
			maps.Copy(def, raw)
			raw = def
			b.rows[i] = def
		}
		fields := Row{}
		for key, value := range raw {
			if key == "$name" {
				name, ok := value.(string)
				if !ok || name == "" {
					return fmt.Errorf("record %d: invalid $name", i+1)
				}
				prepared[i].Name = name

				continue
			}
			if strings.HasPrefix(key, "$") {
				continue
			}
			resolved, err := p.resolve(value, true)
			if err != nil {
				return fmt.Errorf("record %d, field %s: %w", i+1, key, err)
			}
			fields[key] = resolved
		}
		prepared[i].Values = fields
	}
	results, err := insert(b.name, prepared)
	if err != nil {
		return err
	}
	for i, r := range prepared {
		name := r.Name
		if name == "" {
			continue
		}
		if _, exists := p.refsDefinition[name]; exists {
			return fmt.Errorf("duplicating ref name %s", name)
		}
		if len(results) != len(prepared) || results[i] == nil {
			return fmt.Errorf("record %q: inserted values unavailable", name)
		}
		p.refsDefinition[name] = b.rows[i]
		p.refsInserted[name] = results[i]
	}

	return nil
}

func (p *Plan) resolve(value any, column bool) (any, error) {
	switch v := value.(type) {
	case string:
		if strings.Contains(v, "{{") {
			return p.vars.Resolve(v)
		}
		if column && strings.HasPrefix(v, "$eval(") {
			expr, ok := strings.CutSuffix(v[6:], ")")
			if !ok || expr == "" {
				return nil, errors.New("incorrect $eval() usage")
			}

			return Eval(expr), nil
		}
		if strings.HasPrefix(v, "$") {
			if strings.HasSuffix(v, "()") {
				return variables.Generate(v, p.vars.Functions)
			}
			if column || strings.Contains(v, ".") {
				result, err := p.resolveFieldReference(p.refsInserted, v)
				if err != nil {
					return nil, fmt.Errorf("cannot resolve %q: %w", v, err)
				}

				return result, nil
			}
		}
	case []any:
		result := make([]any, len(v))
		for i, item := range v {
			x, err := p.resolve(item, false)
			if err != nil {
				return nil, err
			}
			result[i] = x
		}

		return result, nil
	case map[string]any:
		result := make(map[string]any, len(v))
		for k, item := range v {
			x, err := p.resolve(item, false)
			if err != nil {
				return nil, err
			}
			result[k] = x
		}

		return result, nil
	}

	return value, nil
}
