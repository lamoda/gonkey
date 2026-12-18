package gonkey

import (
	"maps"

	"github.com/lamoda/gonkey/v2/variables"
)

type variableSet struct{ *variables.Variables }

func newVariables() *variableSet { return &variableSet{variables.New()} }

func (vs *variableSet) Merge(other *variableSet) { vs.Variables.Merge(other.Variables) }

func (vs *variableSet) Apply(t *Test) *Test {
	newTest := t.clone()

	if vs == nil {
		return newTest
	}

	newTest.QueryParams = vs.Perform(newTest.QueryParams)
	if newTest.QueryParams != "" && newTest.QueryParams[0] != '?' {
		newTest.QueryParams = "?" + newTest.QueryParams
	}
	for _, check := range newTest.PreparedChecks {
		vs.performInterface(check.Options)
	}
	newTest.Method = vs.Perform(newTest.Method)
	newTest.RequestURL = vs.Perform(newTest.RequestURL)
	newTest.Request = vs.Perform(newTest.Request)
	vs.applyDatabaseCheck(&newTest.DefaultDatabaseCheck)
	for i := range newTest.DatabaseChecks {
		vs.applyDatabaseCheck(&newTest.DatabaseChecks[i])
	}

	newTest.Responses = vs.performResponses(newTest.Responses)
	newTest.Headers = vs.performHeaders(newTest.Headers)

	newTest.ResponseHeaders = maps.Clone(newTest.ResponseHeaders)
	for status, headers := range newTest.ResponseHeaders {
		if headers != nil {
			newTest.ResponseHeaders[status] = vs.performHeaders(headers)
		}
	}

	if newTest.Form != nil {
		newTest.Form = vs.performForm(newTest.Form)
	}

	for _, definition := range newTest.MocksDefinition {
		vs.performInterface(definition)
	}
	vs.performInterface(newTest.MockSettingsDefinition)

	return newTest
}

func (vs *variableSet) applyDatabaseCheck(check *DatabaseCheck) {
	check.Query = vs.Perform(check.Query)
	check.Response = vs.performDbResponses(check.Response)
}

func (vs *variableSet) performInterface(value any) {
	if mapValue, ok := value.(map[string]any); ok {
		for key := range mapValue {
			if strValue, ok := mapValue[key].(string); ok {
				mapValue[key] = vs.Perform(strValue)
			} else {
				vs.performInterface(mapValue[key])
			}
		}
	}
	if arrValue, ok := value.([]any); ok {
		for idx := range arrValue {
			if strValue, ok := arrValue[idx].(string); ok {
				arrValue[idx] = vs.Perform(strValue)
			} else {
				vs.performInterface(arrValue[idx])
			}
		}
	}
}

func (vs *variableSet) performForm(form *Form) *Form {
	files := make(map[string]string, len(form.Files))

	for k, v := range form.Files {
		files[k] = vs.Perform(v)
	}

	fields := make(map[string]string, len(form.Fields))

	for k, v := range form.Fields {
		fields[k] = vs.Perform(v)
	}

	return &Form{Files: files, Fields: fields}
}

func (vs *variableSet) performHeaders(headers map[string]string) map[string]string {
	res := make(map[string]string)

	for k, v := range headers {
		res[k] = vs.Perform(v)
	}

	return res
}

func (vs *variableSet) performResponses(responses map[int]string) map[int]string {
	res := make(map[int]string)

	for k, v := range responses {
		res[k] = vs.Perform(v)
	}

	return res
}

func (vs *variableSet) performDbResponses(responses []string) []string {
	if responses == nil {
		return nil
	}

	res := make([]string, len(responses))

	for idx, v := range responses {
		res[idx] = vs.Perform(v)
	}

	return res
}
