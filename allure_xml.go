package gonkey

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"uuid"
)

// Allure 1 uses XML with microsecond timestamps. Preserve empty elements for legacy readers.
type allureXML struct {
	XMLName   xml.Name   `xml:"ns2:test-suite"`
	Namespace string     `xml:"xmlns:ns2,attr"`
	Start     int64      `xml:"start,attr"`
	Stop      int64      `xml:"stop,attr"`
	Name      string     `xml:"name"`
	Title     string     `xml:"title"`
	Cases     []*xmlCase `xml:"test-cases>test-case"`
	dir       string
}

type xmlCase struct {
	Status string   `xml:"status,attr"`
	Start  int64    `xml:"start,attr"`
	Stop   int64    `xml:"stop,attr"`
	Name   string   `xml:"name"`
	Steps  struct{} `xml:"steps"`
	Story  struct {
		Name  string `xml:"name,attr"`
		Value string `xml:"value,attr"`
	} `xml:"labels>label"`
	Attachments []xmlAttachment `xml:"attachments>attachment"`
	Description string          `xml:"description"`
	Message     string          `xml:"failure>message"`
	Trace       string          `xml:"failure>stack-trace"`
}

type xmlAttachment struct {
	Title  string `xml:"title,attr"`
	Type   string `xml:"type,attr"`
	Size   int    `xml:"size,attr"`
	Source string `xml:"source,attr"`
}

func newAllureXML(dir string) *allureXML {
	return &allureXML{
		dir:       dir,
		Namespace: "urn:model.allure.qatools.yandex.ru",
		Start:     time.Now().UnixMicro(),
		Name:      "Gonkey",
		Title:     "Gonkey",
	}
}

func (o *allureXML) Process(result *Result) error {
	t := result.Test
	testCase := &xmlCase{Name: t.Name, Start: time.Now().UnixMicro(), Description: t.Description}
	if testCase.Description == "" {
		testCase.Description = "No description"
	}
	testCase.Story.Name = "story"
	testCase.Story.Value = result.Path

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
	testCase.Status = status
	testCase.Stop = time.Now().UnixMicro()
	if err != nil {
		parts := strings.Split(err.Error(), "\trace")
		testCase.Message = parts[0]
		testCase.Trace = strings.Join(parts[1:], "\n")
	}
	o.Cases = append(o.Cases, testCase)

	return nil
}

func (o *allureXML) finalize() error {
	if len(o.Cases) == 0 {
		return nil
	}
	o.Stop = time.Now().UnixMicro()
	data, err := xml.Marshal(o)
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(o.dir, uuid.New().String()+"-testsuite.xml"), data, 0o644)
}

func (o *allureXML) attach(test *xmlCase, title, content string) {
	name := uuid.New().String() + "-attachment.txt"
	_ = os.WriteFile(filepath.Join(o.dir, name), []byte(content), 0o644)
	test.Attachments = append(test.Attachments, xmlAttachment{Title: title, Type: "text/plain", Source: name, Size: len(content)})
}
