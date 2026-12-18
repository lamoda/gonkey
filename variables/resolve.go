package variables

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"uuid"
)

type Function func() (string, error)

var callRx = regexp.MustCompile(`^\$(\w+)\(\)$`)

// Generate leaves unregistered functions intact for legacy matchers.
func Generate(value string, functions map[string]Function) (string, error) {
	m := callRx.FindStringSubmatch(value)
	if m == nil {
		return value, nil
	}
	fn, ok := functions[m[1]]
	if !ok {
		if m[1] == "uuid" {
			return uuid.NewV4().String(), nil
		}

		return value, nil
	}
	if fn == nil {
		return "", fmt.Errorf("function %q is nil", m[1])
	}
	result, err := fn()
	if err != nil {
		return "", fmt.Errorf("function %q: %w", m[1], err)
	}

	return result, nil
}

// Text renders YAML and returned JSON values for string templates.
func Text(value any) string {
	// Empty YAML variables render as empty strings, while Resolve keeps the raw nil.
	if value == nil {
		return ""
	}
	if s, ok := value.(string); ok {
		return s
	}
	b, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}

	return string(b)
}

func (vs *Variables) SetValue(name string, value any) {
	v := NewVariable(name, Text(value))
	v.raw = value
	vs.variables[name] = v
}

func (vs *Variables) Get(name string) (any, bool) {
	v := vs.get(name)
	if v == nil {
		return nil, false
	}

	return v.raw, true
}

// Resolve preserves a whole placeholder's type. Substitutions are data and
// are never interpreted as another expression.
func (vs *Variables) Resolve(s string) (any, error) {
	rendered, whole, missing := vs.interpolate(s)
	if missing != "" {
		return nil, fmt.Errorf("variable %q is not defined", missing)
	}
	if whole != nil {
		return whole.raw, nil
	}

	return rendered, nil
}

func (vs *Variables) interpolate(s string) (rendered string, whole *Variable, missing string) {
	if !strings.Contains(s, "{{") {
		return s, nil, ""
	}
	rendered = variableRx.ReplaceAllStringFunc(s, func(token string) string {
		name := variableRx.FindStringSubmatch(token)[1]
		v := vs.get(name)
		if v == nil {
			missing = name

			return token
		}
		if token == s {
			whole = v
		}

		return v.value
	})

	return rendered, whole, missing
}
