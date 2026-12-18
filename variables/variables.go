package variables

import (
	"maps"
	"regexp"
)

type Variables struct {
	Functions map[string]Function
	variables variables
}

type variables map[string]*Variable

var variableRx = regexp.MustCompile(`{{\s*\$(\w+)\s*}}`)

func New() *Variables {
	return &Variables{
		variables: make(variables),
	}
}

// Load adds new variables and replaces values of existing.
func (vs *Variables) Load(variables map[string]string) {
	for n, v := range variables {
		variable := NewVariable(n, v)

		vs.variables[n] = variable
	}
}

// Load adds new variables and replaces values of existing.
func (vs *Variables) Set(name, value string) {
	v := NewVariable(name, value)

	vs.variables[name] = v
}

// Merge adds given variables to set or overrides existed.
func (vs *Variables) Merge(vars *Variables) {
	maps.Copy(vs.variables, vars.variables)
}

func (vs *Variables) Len() int {
	return len(vs.variables)
}

func (vs *Variables) Add(v *Variable) *Variables {
	vs.variables[v.name] = v

	return vs
}

// Unknown tokens may be supplied later by response and mock captures.
func (vs *Variables) Perform(str string) string {
	rendered, _, _ := vs.interpolate(str)
	return rendered
}

func (vs *Variables) get(name string) *Variable {
	v := vs.variables[name]
	if v == nil {
		v = NewFromEnvironment(name)
	}

	return v
}

// LoadWithVariables optionally passes the test context to a fixture loader.
func LoadWithVariables[T any](loader interface{ Load(T) error }, names T, vars *Variables) error {
	if l, ok := loader.(interface {
		LoadWithVariables(T, *Variables) error
	}); ok && vars != nil {
		return l.LoadWithVariables(names, vars)
	}

	return loader.Load(names)
}
