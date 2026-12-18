package response_db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/models"
)

type ResponseMultiDbChecker struct {
	checkers map[string]*ResponseDbChecker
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
	checkers := make(map[string]*ResponseDbChecker, len(dbMap))
	for dbName, cfg := range dbMap {
		checkers[dbName] = newSQLChecker(cfg.DB, cfg.DbType)
	}

	return &ResponseMultiDbChecker{checkers: checkers}
}

func (c *ResponseMultiDbChecker) Check(t *models.Test, result *models.Result) ([]error, error) {
	return c.CheckContext(context.Background(), t, result)
}

func (c *ResponseMultiDbChecker) CheckContext(ctx context.Context, t *models.Test, result *models.Result) ([]error, error) {
	var errors []error

	for _, dbCheck := range t.DatabaseChecks {
		dbChecker, ok := c.checkers[dbCheck.Name]
		if !ok || dbChecker == nil {
			return nil, fmt.Errorf("DB name %s not mapped for test \"%s\"", dbCheck.Name, t.Name)
		}

		errs, err := checker.CheckDatabase(ctx, dbChecker, t, result, dbCheck)
		if err != nil {
			return nil, err
		}

		errors = append(errors, errs...)
	}

	return errors, nil
}
