package variables

import (
	"maps"
	"regexp"

	"github.com/lamoda/gonkey/v2/models"
)

type Variables struct {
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

func (vs *Variables) Apply(t models.TestInterface) models.TestInterface {
	newTest := t.Clone()

	if vs == nil {
		return newTest
	}

	newTest.SetQuery(vs.perform(newTest.ToQuery()))
	newTest.SetMethod(vs.perform(newTest.GetMethod()))
	newTest.SetPath(vs.perform(newTest.Path()))
	newTest.SetRequest(vs.perform(newTest.GetRequest()))
	newTest.SetDbQueryString(vs.perform(newTest.DbQueryString()))
	newTest.SetDbResponseJson(vs.performDbResponses(newTest.DbResponseJson()))

	dbChecks := []models.DatabaseCheck{}
	for _, def := range newTest.GetDatabaseChecks() {
		def.SetDbQueryString(vs.perform(def.DbQueryString()))
		def.SetDbResponseJson(vs.performDbResponses(def.DbResponseJson()))
		dbChecks = append(dbChecks, def)
	}
	newTest.SetDatabaseChecks(dbChecks)

	newTest.SetResponses(vs.performResponses(newTest.GetResponses()))
	newTest.SetHeaders(vs.performHeaders(newTest.Headers()))

	if test, ok := newTest.(interface {
		GetAllResponseHeaders() map[int]map[string]string
		SetResponseHeaders(map[int]map[string]string)
	}); ok {
		responseHeaders := maps.Clone(test.GetAllResponseHeaders())
		for status, headers := range responseHeaders {
			if headers != nil {
				responseHeaders[status] = vs.performHeaders(headers)
			}
		}
		test.SetResponseHeaders(responseHeaders)
	}

	if form := newTest.GetForm(); form != nil {
		newTest.SetForm(vs.performForm(form))
	}

	for _, definition := range newTest.ServiceMocks() {
		vs.performInterface(definition)
	}
	if test, ok := newTest.(models.MockSettingsProvider); ok {
		vs.performInterface(test.MockSettings())
	}

	return newTest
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

func usedVariables(str string) (res []string) {
	matches := variableRx.FindAllStringSubmatch(str, -1)
	for _, match := range matches {
		res = append(res, match[1])
	}

	return res
}

// perform replaces all variables in str to their values
// and returns result string.
func (vs *Variables) perform(str string) string {
	varNames := usedVariables(str)

	for _, k := range varNames {
		if v := vs.get(k); v != nil {
			str = v.Perform(str)
		}
	}

	return str
}

func (vs *Variables) performInterface(value any) {
	if mapValue, ok := value.(map[string]any); ok {
		for key := range mapValue {
			if strValue, ok := mapValue[key].(string); ok {
				mapValue[key] = vs.perform(strValue)
			} else {
				vs.performInterface(mapValue[key])
			}
		}
	}
	if arrValue, ok := value.([]any); ok {
		for idx := range arrValue {
			if strValue, ok := arrValue[idx].(string); ok {
				arrValue[idx] = vs.perform(strValue)
			} else {
				vs.performInterface(arrValue[idx])
			}
		}
	}
}

func (vs *Variables) get(name string) *Variable {
	v := vs.variables[name]
	if v == nil {
		v = NewFromEnvironment(name)
	}

	return v
}

func (vs *Variables) performForm(form *models.Form) *models.Form {
	files := make(map[string]string, len(form.Files))

	for k, v := range form.Files {
		files[k] = vs.perform(v)
	}

	fields := make(map[string]string, len(form.Fields))

	for k, v := range form.Fields {
		fields[k] = vs.perform(v)
	}

	return &models.Form{Files: files, Fields: fields}
}

func (vs *Variables) performHeaders(headers map[string]string) map[string]string {
	res := make(map[string]string)

	for k, v := range headers {
		res[k] = vs.perform(v)
	}

	return res
}

func (vs *Variables) performResponses(responses map[int]string) map[int]string {
	res := make(map[int]string)

	for k, v := range responses {
		res[k] = vs.perform(v)
	}

	return res
}

func (vs *Variables) performDbResponses(responses []string) []string {
	if responses == nil {
		return nil
	}

	res := make([]string, len(responses))

	for idx, v := range responses {
		res[idx] = vs.perform(v)
	}

	return res
}
