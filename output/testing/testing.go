package testing

import (
	"bytes"
	"fmt"
	"text/template"

	"github.com/lamoda/gonkey/v2/models"
)

type Output struct{}

func NewOutput() *Output {
	return &Output{}
}

func (o *Output) Process(result *models.Result) error {
	if !result.Passed() {
		text, err := renderResult(result)
		if err != nil {
			return err
		}
		fmt.Println(text)
	}

	return nil
}

func renderResult(result *models.Result) (string, error) {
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
