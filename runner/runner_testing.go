package runner

import (
	"database/sql"
	"errors"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_body"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/checker/response_header"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/output"
	"github.com/lamoda/gonkey/v2/output/allure_report"
	testingOutput "github.com/lamoda/gonkey/v2/output/testing"
	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
	"github.com/lamoda/gonkey/v2/variables"
)

type RunWithTestingParams struct {
	Server      *httptest.Server
	TestsDir    string
	Mocks       *mocks.Mocks
	FixturesDir string
	DB          *sql.DB
	// If DB parameter present, used to recognize type of database, if not set, by default uses Postgres
	DbType            fixtures.DbType
	OutputFunc        output.OutputInterface
	Checkers          []checker.CheckerInterface
	FixtureLoader     fixtures.Loader
	VariableFunctions map[string]VariableFunction

	// NoSubtests skips the per-case t.Run wrapper. Required inside testing/synctest.Test.
	NoSubtests bool

	// TestIT labels: can be overridden by test-level labels
	AllurePackage   string
	AllureTestClass string
	// AllureDefaultLabels are default labels; AllurePackage/AllureTestClass override package/testClass.
	AllureDefaultLabels []models.AllureLabel
}

func registerMocksEnvironment(m *mocks.Mocks) {
	names := m.GetNames()
	for _, n := range names {
		varName := "GONKEY_MOCK_" + strings.ToUpper(n)
		os.Setenv(varName, m.Service(n).ServerAddr())
	}
}

// RunWithTesting is a helper function the wraps the common Run and provides simple way
// to configure Gonkey by filling the params structure.
func RunWithTesting(t *testing.T, params *RunWithTestingParams) {
	t.Helper()
	var fixturesLoader fixtures.Loader
	if params.DB != nil || params.FixtureLoader != nil {
		fixturesLoader = fixtures.NewLoader(&fixtures.Config{
			Location:      params.FixturesDir,
			DB:            params.DB,
			Debug:         os.Getenv("GONKEY_DEBUG") != "",
			DbType:        params.DbType,
			FixtureLoader: params.FixtureLoader,
		})
	}

	var dbChecker checker.CheckerInterface
	if params.DB != nil {
		dbChecker = response_db.NewCheckerWithDBType(params.DB, params.DbType)
	}
	runWithTesting(t, Config{
		Host:              params.Server.URL,
		Mocks:             params.Mocks,
		FixturesLoader:    fixturesLoader,
		VariableFunctions: params.VariableFunctions,
	}, testingOptions{
		testsDir:     params.TestsDir,
		noSubtests:   params.NoSubtests,
		output:       params.OutputFunc,
		checkers:     params.Checkers,
		allureLabels: buildAllureDefaultLabels(params),
	}, dbChecker)
}

type testingOptions struct {
	testsDir     string
	noSubtests   bool
	output       output.OutputInterface
	checkers     []checker.CheckerInterface
	allureLabels []models.AllureLabel
}

func runWithTesting(t *testing.T, config Config, opts testingOptions, dbChecker checker.CheckerInterface) {
	t.Helper()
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

	loader := yaml_file.NewLoader(opts.testsDir)
	loader.SetFileFilter(os.Getenv("GONKEY_FILE_FILTER"))
	handler := testingHandler{t: t, noSubtests: opts.noSubtests}
	runner := New(&config, loader, handler.HandleTest)

	if opts.output == nil {
		opts.output = testingOutput.NewOutput()
	}
	runner.AddOutput(opts.output)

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
				WithDefaultAllureLabels(opts.allureLabels)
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
	runner.AddCheckers(opts.checkers...)

	err := runner.Run()
	if err != nil {
		t.Fatal(err)
	}
}

func buildAllureDefaultLabels(params *RunWithTestingParams) []models.AllureLabel {
	var labels []models.AllureLabel
	for _, label := range params.AllureDefaultLabels {
		if label.Name == "" || label.Value == "" {
			continue
		}
		labels = upsertAllureLabel(labels, label.Name, label.Value)
	}
	if params.AllurePackage != "" {
		labels = upsertAllureLabel(labels, "package", params.AllurePackage)
	}
	if params.AllureTestClass != "" {
		labels = upsertAllureLabel(labels, "testClass", params.AllureTestClass)
	}

	return labels
}

func upsertAllureLabel(labels []models.AllureLabel, name, value string) []models.AllureLabel {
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

func (h testingHandler) HandleTest(test *models.Test, executeTest testExecutor) error {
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
