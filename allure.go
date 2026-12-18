package gonkey

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"uuid"

	"github.com/lamoda/gonkey/v2/internal/beans"
)

type allureReport struct {
	suite *beans.Suite
	dir   string
}

func (o *allureReport) Process(result *Result) error {
	t := result.Test
	testCase := beans.NewTestCase(t.Name, time.Now())
	o.suite.AddTest(testCase)
	testCase.SetDescriptionOrDefaultValue(t.Description, "No description")
	testCase.AddLabel("story", result.Path)

	o.attach(testCase,
		"Request", fmt.Sprintf(`Query: %s \n Body: %s`, result.Query, result.RequestBody))
	o.attach(testCase,
		"Response", "Body: "+result.ResponseBody)

	for _, summary := range result.AssertionSummaries {
		o.attach(testCase, "Asynchronous assertion", summary)
	}
	for i, dbresult := range result.DatabaseResult {
		if dbresult.Query != "" {
			o.attach(testCase,
				fmt.Sprintf("Db Query #%d", i+1), "SQL string: "+dbresult.Query)
			o.attach(testCase,
				fmt.Sprintf("Db Response #%d", i+1), fmt.Sprintf(`Response: %s`, dbresult.Response))
		}
	}

	status, err := result.allureStatus()
	testCase.End(status, err, time.Now())

	return nil
}

func (a *allureReport) finalize() error {
	a.suite.SetEnd(time.Now())
	if !a.suite.HasTests() {
		return nil
	}

	return writeSuite(a.dir, a.suite)
}

func (a *allureReport) attach(test *beans.TestCase, title, content string) {
	name, _ := writeBuffer(a.dir, content, "txt")
	test.AddAttachment(beans.NewAttachment(title, "text/plain", name, len(content)))
}

func writeBuffer(pathDir, buf, ext string) (string, error) {
	fileName := uuid.New().String() + `-attachment.` + ext
	err := os.WriteFile(filepath.Join(pathDir, fileName), []byte(buf), 0o644)

	return fileName, err
}

func writeSuite(pathDir string, suite *beans.Suite) error {
	b, err := xml.Marshal(suite)
	if err != nil {
		return err
	}
	err = os.WriteFile(filepath.Join(pathDir, uuid.New().String()+`-testsuite.xml`), b, 0o644)
	if err != nil {
		return err
	}

	return nil
}
