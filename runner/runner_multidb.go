package runner

import (
	"database/sql"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/fixtures/multidb"
	"github.com/lamoda/gonkey/v2/internal/testrunner"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/output"
)

// DbMapInstance configures a database for RunWithMultiDb.
//
// Deprecated: Use gonkey.WithSQL or gonkey.WithStorage.
type DbMapInstance struct {
	DB            *sql.DB
	DbType        fixtures.DbType
	FixtureLoader fixtures.Loader
}

// RunWithMultiDbParams configures RunWithMultiDb.
//
// Deprecated: Use gonkey.RunTests with options.
type RunWithMultiDbParams struct {
	Server            *httptest.Server
	TestsDir          string
	Mocks             *mocks.Mocks
	FixturesDir       string
	DbMap             map[string]*DbMapInstance
	OutputFunc        output.OutputInterface
	Checkers          []checker.CheckerInterface
	FixtureLoader     fixtures.LoaderMultiDb
	VariableFunctions map[string]VariableFunction

	// NoSubtests skips the per-case t.Run wrapper. Required inside testing/synctest.Test.
	NoSubtests bool
}

// RunWithMultiDb runs YAML scenarios with named databases.
//
// Deprecated: Use gonkey.RunTests with gonkey.WithSQL or gonkey.WithStorage.
func RunWithMultiDb(t *testing.T, params *RunWithMultiDbParams) {
	t.Helper()

	// Configure fixture loader
	var fixturesLoader fixtures.LoaderMultiDb

	if params.FixtureLoader == nil {
		debug := os.Getenv("GONKEY_DEBUG") != ""
		loaders := make(map[string]fixtures.Loader, len(params.DbMap))
		for connName, dbInstance := range params.DbMap {
			if dbInstance.FixtureLoader != nil {
				loaders[connName] = dbInstance.FixtureLoader

				continue
			}
			loaders[connName] = fixtures.NewLoader(&fixtures.Config{
				DB:       dbInstance.DB,
				Location: params.FixturesDir,
				DbType:   dbInstance.DbType,
				Debug:    debug,
			})
		}
		fixturesLoader = multidb.New(loaders)
	} else {
		fixturesLoader = params.FixtureLoader
	}

	testrunner.RunWithTesting(t, Config{
		Host:                  params.Server.URL,
		Mocks:                 params.Mocks,
		FixturesLoaderMultiDb: fixturesLoader,
		VariableFunctions:     params.VariableFunctions,
	}, testrunner.TestingOptions{
		TestsDir:   params.TestsDir,
		NoSubtests: params.NoSubtests,
		Output:     params.OutputFunc,
		Checkers:   params.Checkers,
	}, response_db.NewMultiDbCheckerWithConfig(getDbCheckerConfigs(params.DbMap)))
}

func getDbCheckerConfigs(dbMap map[string]*DbMapInstance) map[string]response_db.DBConfig {
	result := make(map[string]response_db.DBConfig, len(dbMap))

	for dbName, conn := range dbMap {
		result[dbName] = response_db.DBConfig{DB: conn.DB, DbType: conn.DbType}
	}

	return result
}
