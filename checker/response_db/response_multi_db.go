package response_db

import (
	"database/sql"
	"fmt"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/models"
)

type ResponseMultiDbChecker struct {
	checkers map[string]MultiDBCheckerInstance
}

type MultiDBCheckerInstance interface {
	check(testName string, ignoreOrdering bool, t models.DatabaseCheck, result *models.Result, queryIndex int) ([]error, error)
}

// DBConfig configures a named SQL connection for database response checks.
type DBConfig struct {
	DB     *sql.DB
	DbType fixtures.DbType
}

func NewMultiDbChecker(dbMap map[string]*sql.DB) checker.CheckerInterface {
	configs := make(map[string]DBConfig, len(dbMap))
	for dbName, db := range dbMap {
		configs[dbName] = DBConfig{DB: db, DbType: fixtures.Postgres}
	}

	return NewMultiDbCheckerWithConfig(configs)
}

// NewMultiDbCheckerWithConfig creates a checker with a database type per connection.
func NewMultiDbCheckerWithConfig(dbMap map[string]DBConfig) checker.CheckerInterface {
	checkers := make(map[string]MultiDBCheckerInstance, len(dbMap))
	for dbName, cfg := range dbMap {
		checkers[dbName] = newSQLChecker(cfg.DB, cfg.DbType)
	}

	return &ResponseMultiDbChecker{checkers: checkers}
}

func (c *ResponseMultiDbChecker) Check(t models.TestInterface, result *models.Result) ([]error, error) {
	var errors []error

	for _, dbCheck := range t.GetDatabaseChecks() {
		dbChecker, ok := c.checkers[dbCheck.DbNameString()]
		if !ok || dbChecker == nil {
			return nil, fmt.Errorf("DB name %s not mapped not found for test \"%s\"", dbCheck.DbNameString(), t.GetName())
		}

		queryIndex := len(result.DatabaseResult)
		errs, err := dbChecker.check(t.GetName(), t.IgnoreDbOrdering(), dbCheck, result, queryIndex)
		if err != nil {
			return nil, err
		}

		errors = append(errors, errs...)
	}

	return errors, nil
}
