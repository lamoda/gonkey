package gonkey

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"testing"
	"text/template"
)

func (o *runOptions) runWithTesting(t *testing.T) {
	t.Helper()
	handler := testingHandler{t: t, noSubtests: o.noSubtests}
	runner := o.runner(handler.handleTest)
	if o.output == nil {
		runner.AddOutput(testingOutput{})
	}
	if o.allureDir == "" {
		o.allureDir = os.Getenv("GONKEY_ALLURE_DIR")
		o.allureFormat = os.Getenv("GONKEY_ALLURE_FORMAT")
	}
	if err := o.execute(runner); err != nil {
		t.Fatal(err)
	}
}

type testingHandler struct {
	t          *testing.T
	noSubtests bool
}

func (h testingHandler) handleTest(test *Test, executeTest testExecutor) error {
	var returnErr error
	runCase := func(t *testing.T) {
		result, err := executeTest(test)
		if err != nil {
			if errors.Is(err, errTestSkipped) || errors.Is(err, errTestBroken) {
				t.Skip()

				return
			}
			returnErr = err
			t.Fatal(err)

			return
		}

		if !result.Passed() {
			t.Fail()
		}
	}

	if h.noSubtests {
		runCase(h.t)

		return returnErr
	}

	h.t.Run(test.Name, runCase)

	return returnErr
}

type testingOutput struct{}

func (testingOutput) Process(result *Result) error {
	if !result.Passed() {
		text, err := renderTestingResult(result)
		if err != nil {
			return err
		}
		fmt.Println(text)
	}

	return nil
}

func renderTestingResult(result *Result) (string, error) {
	text := `
       Name: {{ .Test.Name }}
       Description:
{{- if .Test.Description }}{{ .Test.Description }}{{ else }}{{ " No description" }}{{ end }}
       File: {{ .Test.Filename }}

Request:
     Method: {{ .RequestMethod }}
       Path: {{ .Path }}
      Query: {{ .Query }}
{{- if .RequestHeaders }}
    Headers:
{{- range $key, $values := .RequestHeaders }}
      {{ $key }}: {{ range $i, $value := $values }}{{ if $i }}, {{ end }}{{ $value }}{{ end }}
{{- end }}
{{- end }}
{{- if .RequestCookies }}
    Cookies:
{{- range .RequestCookies }}
      {{ .Name }}: {{ .Value }}
{{- end }}
{{- end }}
       Body:
{{ if .RequestBody }}{{ .RequestBody }}{{ else }}{{ "<no body>" }}{{ end }}

Response:
     Status: {{ .ResponseStatus }}
       Body:
{{ if .ResponseBody }}{{ .ResponseBody }}{{ else }}{{ "<no body>" }}{{ end }}

{{ range $i, $dbr := .DatabaseResult }}
{{ if $dbr.Query }}
       Db Request #{{ inc $i }}:
{{ $dbr.Query }}
       Db Response #{{ inc $i }}:
{{ range $value := $dbr.Response }}
{{ $value }}{{ end }}
{{ end }}
{{ end }}

{{ if .Errors }}
     Result: {{ "ERRORS!" }}

Errors:
{{ range $i, $e := .Errors }}
{{ inc $i }}) {{ $e.Error }}
{{ end }}
{{ else }}
     Result: {{ "OK" }}
{{ end }}
`

	funcMap := template.FuncMap{
		"inc": func(i int) int { return i + 1 },
	}

	var buffer bytes.Buffer
	t := template.Must(template.New("letter").Funcs(funcMap).Parse(text))
	if err := t.Execute(&buffer, result); err != nil {
		return "", err
	}

	return buffer.String(), nil
}
