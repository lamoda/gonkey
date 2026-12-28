package beans

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

func TestXMLTimestampsInMilliseconds(t *testing.T) {
	start := time.Unix(1700000000, 123456789)
	stop := start.Add(2 * time.Second)
	suite := NewSuite("suite", start)
	test := NewTestCase("test", start)
	step := NewStep("step", start)
	step.End("passed", stop)
	test.AddStep(step)
	test.End("passed", nil, stop)
	suite.AddTest(test)
	suite.SetEnd(stop)

	data, err := xml.Marshal(suite)
	if err != nil {
		t.Fatal(err)
	}
	for _, attr := range []string{`start="1700000000123"`, `stop="1700000002123"`} {
		if strings.Count(string(data), attr) != 3 {
			t.Errorf("expected %s on suite, test and step, got %s", attr, data)
		}
	}
}
