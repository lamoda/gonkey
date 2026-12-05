package runner

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/aerospike/aerospike-client-go/v5"
	"github.com/joho/godotenv"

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
	aerospikeAdapter "github.com/lamoda/gonkey/v2/storage/aerospike"
	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
	"github.com/lamoda/gonkey/v2/variables"
)

type Aerospike struct {
	*aerospike.Client
	Namespace string
}

type RunWithTestingParams struct {
	Server      *httptest.Server
	TestsDir    string
	Mocks       *mocks.Mocks
	FixturesDir string
	DB          *sql.DB
	Aerospike   Aerospike
	// If DB parameter present, used to recognize type of database, if not set, by default uses Postgres
	DbType        fixtures.DbType
	EnvFilePath   string
	OutputFunc    output.OutputInterface
	Checkers      []checker.CheckerInterface
	FixtureLoader fixtures.Loader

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
		varName := fmt.Sprintf("GONKEY_MOCK_%s", strings.ToUpper(n))
		os.Setenv(varName, m.Service(n).ServerAddr())
	}
}

// RunWithTesting is a helper function the wraps the common Run and provides simple way
// to configure Gonkey by filling the params structure.
func RunWithTesting(t *testing.T, params *RunWithTestingParams) {
	var mocksLoader *mocks.Loader
	if params.Mocks != nil {
		mocksLoader = mocks.NewLoader(params.Mocks)
		registerMocksEnvironment(params.Mocks)
	}

	if params.EnvFilePath != "" {
		if err := godotenv.Load(params.EnvFilePath); err != nil {
			t.Fatal(err)
		}
	}

	debug := os.Getenv("GONKEY_DEBUG") != ""

	var fixturesLoader fixtures.Loader
	if params.DB != nil || params.Aerospike.Client != nil || params.FixtureLoader != nil {
		fixturesLoader = fixtures.NewLoader(&fixtures.Config{
			Location:      params.FixturesDir,
			DB:            params.DB,
			Aerospike:     aerospikeAdapter.New(params.Aerospike.Client, params.Aerospike.Namespace),
			Debug:         debug,
			DbType:        params.DbType,
			FixtureLoader: params.FixtureLoader,
		})
	}

	var proxyURL *url.URL
	if os.Getenv("HTTP_PROXY") != "" {
		httpURL, err := url.Parse(os.Getenv("HTTP_PROXY"))
		if err != nil {
			t.Fatal(err)
		}
		proxyURL = httpURL
	}

	runner := initRunner(t, params, mocksLoader, fixturesLoader, proxyURL)

	if params.OutputFunc != nil {
		runner.AddOutput(params.OutputFunc)
	} else {
		runner.AddOutput(testingOutput.NewOutput())
	}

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
				WithDefaultAllureLabels(buildAllureDefaultLabels(params))
			defer allureOutput.Finalize()
			runner.AddOutput(allureOutput)
		default:
			t.Fatalf("unknown GONKEY_ALLURE_FORMAT: %s (supported: v1, v2, xml, json)", allureFormat)
		}
	}

	addCheckers(runner, params)

	err := runner.Run()
	if err != nil {
		t.Fatal(err)
	}
}

func initRunner(
	t *testing.T,
	params *RunWithTestingParams,
	mocksLoader *mocks.Loader,
	fixturesLoader fixtures.Loader,
	proxyURL *url.URL,
) *Runner {
	yamlLoader := yaml_file.NewLoader(params.TestsDir)
	yamlLoader.SetFileFilter(os.Getenv("GONKEY_FILE_FILTER"))

	handler := testingHandler{t: t, noSubtests: params.NoSubtests}
	runner := New(
		&Config{
			Host:           params.Server.URL,
			Mocks:          params.Mocks,
			MocksLoader:    mocksLoader,
			FixturesLoader: fixturesLoader,
			Variables:      variables.New(),
			HTTPProxyURL:   proxyURL,
		},
		yamlLoader,
		handler.HandleTest,
	)

	return runner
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

func addCheckers(runner *Runner, params *RunWithTestingParams) {
	runner.AddCheckers(response_body.NewChecker())
	runner.AddCheckers(response_header.NewChecker())

	if params.DB != nil {
		runner.AddCheckers(response_db.NewChecker(params.DB))
	}

	runner.AddCheckers(params.Checkers...)
}

type testingHandler struct {
	t          *testing.T
	noSubtests bool
}

func (h testingHandler) HandleTest(test models.TestInterface, executeTest testExecutor) error {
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

	h.t.Run(test.GetName(), runCase)

	return returnErr
}
