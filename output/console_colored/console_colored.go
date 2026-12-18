package console_colored

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"text/template"

	"github.com/lamoda/gonkey/v2/internal/color"
	"github.com/lamoda/gonkey/v2/models"
)

const dotsPerLine = 80

type ConsoleColoredOutput struct {
	verbose       bool
	dots          int
	coloredPrintf func(format string, a ...any)
}

func NewOutput(verbose bool) *ConsoleColoredOutput {
	return &ConsoleColoredOutput{
		verbose:       verbose,
		coloredPrintf: color.New().PrintfFunc(),
	}
}

func (o *ConsoleColoredOutput) Process(result *models.Result) error {
	if !result.Passed() || o.verbose {
		text, err := renderResult(result)
		if err != nil {
			return err
		}
		o.coloredPrintf("%s", text)
		if o.verbose {
			for _, summary := range result.AssertionSummaries {
				o.coloredPrintf("%s\n", summary)
			}
		}
	} else {
		o.coloredPrintf(".")
		o.dots++
		if o.dots%dotsPerLine == 0 {
			o.coloredPrintf("\n")
		}
	}

	return nil
}

func renderResult(result *models.Result) (string, error) {
	text := `
       Name: {{ green .Test.Name }}
       Description: 
{{- if .Test.Description }}{{ green .Test.Description }}{{ else }}{{ green " No description" }}{{ end }}
       File: {{ green .Test.Filename }}

Request:
     Method: {{ cyan .RequestMethod }}
       Path: {{ cyan .Path }}
      Query: {{ cyan .Query }}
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
{{ if .RequestBody }}{{ cyan .RequestBody }}{{ else }}{{ cyan "<no body>" }}{{ end }}

Response:
     Status: {{ cyan .ResponseStatus }}
       Body:
{{ if .ResponseBody }}{{ yellow .ResponseBody }}{{ else }}{{ yellow "<no body>" }}{{ end }}

{{ range $i, $dbr := .DatabaseResult }}
{{ if $dbr.Query }}
       Db Request #{{ inc $i }}:
{{ cyan $dbr.Query }}
       Db Response #{{ inc $i }}:
{{ range $value := $dbr.Response }}
{{ yellow $value }}{{ end }}
{{ end }}
{{ end }}

{{ if .Errors }}
     Result: {{ danger "ERRORS!" }}

Errors:
{{ formatErrors .Errors }}
{{ else }}
     Result: {{ success "OK" }}
{{ end }}
`

	var buffer bytes.Buffer
	t := template.Must(template.New("letter").Funcs(templateFuncMap()).Parse(text))
	if err := t.Execute(&buffer, result); err != nil {
		return "", err
	}

	return buffer.String(), nil
}

func templateFuncMap() template.FuncMap {
	return template.FuncMap{
		"green":        color.GreenString,
		"cyan":         color.CyanString,
		"yellow":       color.YellowString,
		"danger":       color.New(color.FgHiWhite, color.BgRed).Sprint,
		"success":      color.New(color.FgHiWhite, color.BgGreen).Sprint,
		"inc":          func(i int) int { return i + 1 },
		"formatErrors": formatErrorsWithCategories,
	}
}

func formatErrorsWithCategories(errs []error) string {
	if len(errs) == 0 {
		return ""
	}

	var result strings.Builder
	var prevCategory models.ErrorCategory

	for i, err := range errs {
		currentCategory := models.ErrorCategory("")

		if checkErr, ok := errors.AsType[*models.CheckError](err); ok {
			currentCategory = checkErr.GetCategory()
		}

		// Add empty line between different error categories
		if i > 0 && prevCategory != "" && currentCategory != prevCategory {
			result.WriteString("\n")
		}

		result.WriteString(fmt.Sprintf("%d) %s\n", i+1, err.Error()))
		prevCategory = currentCategory
	}

	return result.String()
}

func (o *ConsoleColoredOutput) ShowSummary(summary *models.Summary) {
	o.coloredPrintf(
		"\nsuccess %d, failed %d, skipped %d, broken %d, total %d\n",
		summary.Total-summary.Broken-summary.Failed-summary.Skipped,
		summary.Failed,
		summary.Skipped,
		summary.Broken,
		summary.Total,
	)
}
