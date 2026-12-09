package runner

import (
	"database/sql"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/internal/testrunner"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/output"
)

// RunWithTestingParams configures RunWithTesting.
//
// Deprecated: Use gonkey.RunTests with options.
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

// RunWithTesting runs YAML scenarios against a test server.
//
// Deprecated: Use gonkey.RunTests.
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
	testrunner.RunWithTesting(t, Config{
		Host:              params.Server.URL,
		Mocks:             params.Mocks,
		FixturesLoader:    fixturesLoader,
		VariableFunctions: params.VariableFunctions,
	}, testrunner.TestingOptions{
		TestsDir:     params.TestsDir,
		NoSubtests:   params.NoSubtests,
		Output:       params.OutputFunc,
		Checkers:     params.Checkers,
		AllureLabels: buildAllureDefaultLabels(params),
	}, dbChecker)
}

func buildAllureDefaultLabels(params *RunWithTestingParams) []models.AllureLabel {
	var labels []models.AllureLabel
	for _, label := range params.AllureDefaultLabels {
		if label.Name == "" || label.Value == "" {
			continue
		}
		labels = testrunner.UpsertAllureLabel(labels, label.Name, label.Value)
	}
	if params.AllurePackage != "" {
		labels = testrunner.UpsertAllureLabel(labels, "package", params.AllurePackage)
	}
	if params.AllureTestClass != "" {
		labels = testrunner.UpsertAllureLabel(labels, "testClass", params.AllureTestClass)
	}

	return labels
}
