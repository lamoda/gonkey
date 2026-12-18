package gonkey

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"text/template"

	"github.com/lamoda/gonkey/v2/internal/color"
)

const dotsPerLine = 80

// ConsoleOutput prints progress and failure details to stdout.
// Use a separate instance for each run.
type ConsoleOutput struct {
	Verbose bool
	dots    int
}

func (o *ConsoleOutput) Process(result *Result) error {
	printColor := color.New().PrintfFunc()
	if !result.Passed() || o.Verbose {
		text, err := renderResult(result)
		if err != nil {
			return err
		}
		printColor("%s", text)
		if o.Verbose {
			for _, summary := range result.AssertionSummaries {
				printColor("%s\n", summary)
			}
		}
	} else {
		printColor(".")
		o.dots++
		if o.dots%dotsPerLine == 0 {
			printColor("\n")
		}
	}

	return nil
}

func renderResult(result *Result) (string, error) {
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
	var prevCategory ErrorCategory

	for i, err := range errs {
		currentCategory := ErrorCategory("")

		if checkErr, ok := errors.AsType[*CheckError](err); ok {
			currentCategory = checkErr.Category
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
