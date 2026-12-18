package yaml_file

import (
	"go.yaml.in/yaml/v4"

	"github.com/lamoda/gonkey/v2/compare"
	"github.com/lamoda/gonkey/v2/models"
)

type TestDefinition struct {
	typedVariables           map[string]any
	Eventually               yaml.Node                 `yaml:"eventually" json:"eventually"`
	LegacyKafka              map[string]any            `json:"kafka" yaml:"kafka"`
	Name                     string                    `json:"name" yaml:"name"`
	Description              string                    `json:"description" yaml:"description"`
	Status                   string                    `json:"status" yaml:"status"`
	Variables                map[string]string         `json:"variables" yaml:"variables"`
	VariablesToSet           VariablesToSet            `json:"variables_to_set" yaml:"variables_to_set"`
	Form                     *models.Form              `json:"form" yaml:"form"`
	Method                   string                    `json:"method" yaml:"method"`
	RequestURL               string                    `json:"path" yaml:"path"`
	QueryParams              string                    `json:"query" yaml:"query"`
	RequestTmpl              string                    `json:"request" yaml:"request"`
	RequestFromFile          *JSONFileDefinition       `json:"requestFromFile" yaml:"requestFromFile"`
	ResponseTmpls            map[int]string            `json:"response" yaml:"response"`
	ResponseFromFile         *JSONFileDefinition       `json:"responseFromFile" yaml:"responseFromFile"`
	ResponseHeaders          map[int]map[string]string `json:"responseHeaders" yaml:"responseHeaders"`
	BeforeScriptParams       scriptParams              `json:"beforeScript" yaml:"beforeScript"`
	AfterRequestScriptParams scriptParams              `json:"afterRequestScript" yaml:"afterRequestScript"`
	HeadersVal               map[string]string         `json:"headers" yaml:"headers"`
	CookiesVal               map[string]string         `json:"cookies" yaml:"cookies"`
	Cases                    []CaseData                `json:"cases" yaml:"cases"`
	ComparisonParams         compare.Params            `json:"comparisonParams" yaml:"comparisonParams"`
	FixtureFiles             []string                  `json:"fixtures" yaml:"fixtures"`
	FixturesListMultiDb      models.FixturesMultiDb    `json:"fixturesWithDb" yaml:"fixturesWithDb"`
	MocksDefinition          map[string]any            `json:"mocks" yaml:"mocks"`
	MockSettingsDefinition   map[string]any            `json:"mockSettings" yaml:"mockSettings"`
	PauseValue               int                       `json:"pause" yaml:"pause"`
	Retry                    retryPolicy               `json:"retry" yaml:"retry"`
	DbQueryTmpl              string                    `json:"dbQuery" yaml:"dbQuery"`
	DbResponseTmpl           []string                  `json:"dbResponse" yaml:"dbResponse"`
	DatabaseChecks           []DatabaseCheck           `json:"dbChecks" yaml:"dbChecks"`

	// Allure metadata (for TMS integration: TestIT, Allure TestOps, etc.)
	Allure *models.AllureMetadata `json:"allure" yaml:"allure"`
}

// JSONFileDefinition loads a JSON body from a file and optionally replaces
// values at dotted object paths (array indexes can use bracket notation).
type JSONFileDefinition struct {
	File           string         `json:"file" yaml:"file"`
	OverrideParams map[string]any `json:"overrideParams" yaml:"overrideParams"`
}

type CaseData struct {
	Eventually             yaml.Node              `yaml:"eventually" json:"eventually"`
	Name                   string                 `json:"name" yaml:"name"`
	Description            string                 `json:"description" yaml:"description"`
	RequestArgs            map[string]any         `json:"requestArgs" yaml:"requestArgs"`
	ResponseArgs           map[int]map[string]any `json:"responseArgs" yaml:"responseArgs"`
	BeforeScriptArgs       map[string]any         `json:"beforeScriptArgs" yaml:"beforeScriptArgs"`
	AfterRequestScriptArgs map[string]any         `json:"afterRequestScriptArgs" yaml:"afterRequestScriptArgs"`
	DbQueryArgs            map[string]any         `json:"dbQueryArgs" yaml:"dbQueryArgs"`
	DbResponseArgs         map[string]any         `json:"dbResponseArgs" yaml:"dbResponseArgs"`
	DbResponse             []string               `json:"dbResponse" yaml:"dbResponse"`
	Variables              map[string]any         `json:"variables" yaml:"variables"`
}

type DatabaseCheck struct {
	Eventually     yaml.Node      `yaml:"eventually" json:"eventually"`
	Options        map[string]any `json:"options" yaml:"options"`
	DbName         string         `json:"dbName" yaml:"dbName"`
	DbQueryTmpl    string         `json:"dbQuery" yaml:"dbQuery"`
	DbResponseTmpl []string       `json:"dbResponse" yaml:"dbResponse"`
}

type scriptParams struct {
	PathTmpl string `json:"path" yaml:"path"`
	Timeout  int    `json:"timeout" yaml:"timeout"`
}

type retryPolicy struct {
	Count     int    `json:"count" yaml:"count"`
	Frequency string `json:"frequency" yaml:"frequency"`
}

type VariablesToSet map[int]map[string]string

/*
There can be two types of data in yaml-file:
 1. JSON-paths:
    VariablesToSet:
    <code1>:
    <varName1>: <JSON_Path1>
    <varName2>: <JSON_Path2>
 2. Plain text:
    VariablesToSet:
    <code1>: <varName1>
    <code2>: <varName2>
    ...
    In this case we unmarshall values to format similar to JSON-paths format with empty paths:
    VariablesToSet:
    <code1>:
    <varName1>: ""
    <code2>:
    <varName2>: ""
*/
func (v *VariablesToSet) UnmarshalYAML(unmarshal func(any) error) error {
	res := make(map[int]map[string]string)

	// try to unmarshall as plaint text
	var plain map[int]string
	if err := unmarshal(&plain); err == nil {
		for code, varName := range plain {
			res[code] = map[string]string{
				varName: "",
			}
		}

		*v = res

		return nil
	}

	// json-paths
	if err := unmarshal(&res); err != nil {
		return err
	}

	*v = res

	return nil
}
