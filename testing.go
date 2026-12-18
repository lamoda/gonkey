package gonkey

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/mocks"
)

func (o *runOptions) runWithTesting(t *testing.T) {
	t.Helper()
	handler := testingHandler{t: t, noSubtests: o.noSubtests}
	runner := o.runner(handler.HandleTest)
	if o.output == nil {
		runner.AddOutput(newTestingOutput())
	}
	if o.allureDir == "" {
		o.allureDir = os.Getenv("GONKEY_ALLURE_DIR")
		o.allureFormat = os.Getenv("GONKEY_ALLURE_FORMAT")
	}
	if err := o.execute(runner); err != nil {
		t.Fatal(err)
	}
}

func registerMocksEnvironment(m *mocks.Mocks) {
	names := m.GetNames()
	for _, n := range names {
		varName := "GONKEY_MOCK_" + strings.ToUpper(n)
		os.Setenv(varName, m.Service(n).ServerAddr())
	}
}

func upsertAllureLabel(labels []AllureLabel, name, value string) []AllureLabel {
	for i := range labels {
		if labels[i].Name == name {
			labels[i].Value = value

			return labels
		}
	}

	return append(labels, AllureLabel{Name: name, Value: value})
}

type testingHandler struct {
	t          *testing.T
	noSubtests bool
}

func (h testingHandler) HandleTest(test *Test, executeTest testExecutor) error {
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
