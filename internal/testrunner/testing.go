package testrunner

import (
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_body"
	"github.com/lamoda/gonkey/v2/checker/response_header"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/output"
	"github.com/lamoda/gonkey/v2/output/allure_report"
	testingOutput "github.com/lamoda/gonkey/v2/output/testing"
	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
	"github.com/lamoda/gonkey/v2/variables"
)

type TestingOptions struct {
	TestsDir     string
	NoSubtests   bool
	Output       output.OutputInterface
	Checkers     []checker.CheckerInterface
	AllureLabels []models.AllureLabel
	LoadFixtures func(*models.Test, *variables.Variables) error
}

func RunWithTesting(t *testing.T, config Config, opts TestingOptions, dbChecker checker.CheckerInterface) {
	t.Helper()
	config.Context = t.Context()
	if config.Mocks != nil {
		config.MocksLoader = mocks.NewLoader(config.Mocks)
		registerMocksEnvironment(config.Mocks)
	}

	if proxy := os.Getenv("HTTP_PROXY"); proxy != "" {
		proxyURL, err := url.Parse(proxy)
		if err != nil {
			t.Fatal(err)
		}
		config.HTTPProxyURL = proxyURL
	}
	config.Variables = variables.New()

	loader := yaml_file.NewLoader(opts.TestsDir)
	loader.SetFileFilter(os.Getenv("GONKEY_FILE_FILTER"))
	handler := testingHandler{t: t, noSubtests: opts.NoSubtests}
	runner := New(&config, loader, handler.HandleTest)
	if opts.LoadFixtures != nil {
		runner.loadWithVariables = opts.LoadFixtures
	}

	if opts.Output == nil {
		opts.Output = testingOutput.NewOutput()
	}
	runner.AddOutput(opts.Output)

	if allureDir := os.Getenv("GONKEY_ALLURE_DIR"); allureDir != "" {
		allureFormat := os.Getenv("GONKEY_ALLURE_FORMAT")
		if allureFormat == "" {
			allureFormat = "v2"
		}

		switch allureFormat {
		case "v1", "xml":
			allureOutput := allure_report.NewOutput("Gonkey", allureDir)
			defer allureOutput.Finalize()
			runner.AddOutput(allureOutput)
		case "v2", "json":
			allureOutput := allure_report.NewAllure2Output(allureDir).
				WithDefaultAllureLabels(opts.AllureLabels)
			defer allureOutput.Finalize()
			runner.AddOutput(allureOutput)
		default:
			t.Fatalf("unknown GONKEY_ALLURE_FORMAT: %s (supported: v1, v2, xml, json)", allureFormat)
		}
	}

	runner.AddCheckers(response_body.NewChecker(), response_header.NewChecker())
	if dbChecker != nil {
		runner.AddCheckers(dbChecker)
	}
	runner.AddCheckers(opts.Checkers...)

	err := runner.Run()
	if err != nil {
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

func UpsertAllureLabel(labels []models.AllureLabel, name, value string) []models.AllureLabel {
	for i := range labels {
		if labels[i].Name == name {
			labels[i].Value = value

			return labels
		}
	}

	return append(labels, models.AllureLabel{Name: name, Value: value})
}

type testingHandler struct {
	t          *testing.T
	noSubtests bool
}

func (h testingHandler) HandleTest(test *models.Test, executeTest Executor) error {
	var returnErr error
	runCase := func(t *testing.T) {
		result, err := executeTest(test)
		if err != nil {
			if errors.Is(err, ErrTestSkipped) || errors.Is(err, ErrTestBroken) {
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
