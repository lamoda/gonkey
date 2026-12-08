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
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/output"
)

type DbMapInstance struct {
	DB            *sql.DB
	DbType        fixtures.DbType
	FixtureLoader fixtures.Loader
}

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

// RunWithMultiDb is a helper function the wraps the common Run and provides simple way
// to configure Gonkey by filling the params structure.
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

	runWithTesting(t, Config{
		Host:                  params.Server.URL,
		Mocks:                 params.Mocks,
		FixturesLoaderMultiDb: fixturesLoader,
		VariableFunctions:     params.VariableFunctions,
	}, testingOptions{
		testsDir:   params.TestsDir,
		noSubtests: params.NoSubtests,
		output:     params.OutputFunc,
		checkers:   params.Checkers,
	}, response_db.NewMultiDbCheckerWithConfig(getDbCheckerConfigs(params.DbMap)))
}

func getDbCheckerConfigs(dbMap map[string]*DbMapInstance) map[string]response_db.DBConfig {
	result := make(map[string]response_db.DBConfig, len(dbMap))

	for dbName, conn := range dbMap {
		result[dbName] = response_db.DBConfig{DB: conn.DB, DbType: conn.DbType}
	}

	return result
}
