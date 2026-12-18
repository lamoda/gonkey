package response_db

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/compare"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/internal/color"
	"github.com/lamoda/gonkey/v2/internal/diff"
	"github.com/lamoda/gonkey/v2/models"
)

type ResponseDbChecker struct {
	query func(context.Context, string) ([]string, error)
}

func NewChecker(dbConnect *sql.DB) checker.CheckerInterface {
	return NewCheckerWithDBType(dbConnect, fixtures.Postgres)
}

// NewCheckerWithDBType creates a SQL checker for the configured database type.
func NewCheckerWithDBType(db *sql.DB, dbType fixtures.DbType) checker.CheckerInterface {
	return newSQLChecker(db, dbType)
}

func newSQLChecker(db *sql.DB, dbType fixtures.DbType) *ResponseDbChecker {
	queryRows := queryPostgresRows
	if dbType == fixtures.Mysql {
		queryRows = queryMySQLRows
	}

	return &ResponseDbChecker{query: func(ctx context.Context, query string) ([]string, error) {
		return queryRows(ctx, query, db)
	}}
}

// NewCheckerWithQuery creates a checker that uses query to execute dbQuery
// and return one JSON string per row.
func NewCheckerWithQuery(query func(string) ([]string, error)) checker.CheckerInterface {
	return &ResponseDbChecker{query: func(_ context.Context, q string) ([]string, error) { return query(q) }}
}

// NewCheckerWithContextQuery runs queries with the assertion deadline while preserving
// the adapter context's values, cancellation and earlier deadline.
func NewCheckerWithContextQuery(base context.Context, query func(context.Context, string) ([]string, error)) checker.CheckerInterface {
	return &ResponseDbChecker{query: func(ctx context.Context, q string) ([]string, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if ctx.Done() == nil {
			return query(base, q)
		}
		var queryCtx context.Context
		var cancel context.CancelFunc
		if deadline, ok := ctx.Deadline(); ok {
			queryCtx, cancel = context.WithDeadline(base, deadline)
		} else {
			queryCtx, cancel = context.WithCancel(base)
		}
		done := make(chan struct{})
		stop := context.AfterFunc(ctx, func() { cancel(); close(done) })
		defer func() {
			if !stop() {
				<-done
			}
			cancel()
		}()

		return query(queryCtx, q)
	}}
}

// CheckRows applies the standard comparison and polling rules to a storage
// query returning one JSON string per row.
func CheckRows(
	ctx context.Context,
	t *models.Test,
	result *models.Result,
	query func(context.Context, string) ([]string, error),
) ([]error, error) {
	c := ResponseDbChecker{query: query}

	return c.CheckContext(ctx, t, result)
}

func (c *ResponseDbChecker) Check(t *models.Test, result *models.Result) ([]error, error) {
	return c.CheckContext(context.Background(), t, result)
}

func (c *ResponseDbChecker) CheckContext(ctx context.Context, t *models.Test, result *models.Result) ([]error, error) {
	var errors []error
	for _, dbCheck := range t.AllDatabaseChecks() {
		if dbCheck.Eventually != nil {
			errs, err := checker.CheckDatabase(ctx, c, t, result, dbCheck)
			if err != nil {
				return nil, err
			}
			errors = append(errors, errs...)

			continue
		}
		queryIndex := len(result.DatabaseResult)
		errs, err := c.check(ctx, t.Name, t.ComparisonParams.IgnoreDbOrdering, dbCheck, result, queryIndex)
		if err != nil {
			return nil, err
		}
		errors = append(errors, errs...)
	}

	return errors, nil
}

func (c *ResponseDbChecker) check(
	ctx context.Context, testName string,
	ignoreOrdering bool,
	t models.DatabaseCheck,
	result *models.Result,
	queryIndex int,
) ([]error, error) {
	if t.Query == "" && t.Response == nil {
		return nil, nil
	}

	if t.Query == "" {
		return nil, fmt.Errorf("DB query not found for test \"%s\"", testName)
	}

	if t.Response == nil {
		return nil, fmt.Errorf("expected DB response not found for test \"%s\"", testName)
	}

	actualDbResponse, err := c.query(ctx, t.Query)
	if err != nil {
		return nil, err
	}

	result.DatabaseResult = append(
		result.DatabaseResult,
		models.DatabaseResult{Query: t.Query, Response: actualDbResponse},
	)

	return CompareResponse(testName, ignoreOrdering, t.Query, t.Response, actualDbResponse, queryIndex)
}

func toJSONArray(items []string, qual, testName string) ([]any, error) {
	itemJSONs := make([]any, 0, len(items))
	for i, row := range items {
		var itemJSON any
		if err := json.Unmarshal([]byte(row), &itemJSON); err != nil {
			return nil, fmt.Errorf(
				"invalid JSON in the %s DB response for test %s:\n row #%d:\n %s\n error:\n%s",
				qual,
				testName,
				i,
				row,
				err.Error(),
			)
		}
		itemJSONs = append(itemJSONs, itemJSON)
	}

	return itemJSONs, nil
}

func compareDbResponseLength(expected, actual []string, query any) error {
	var err error

	if len(expected) != len(actual) {
		err = fmt.Errorf(
			"quantity of items in database do not match (-expected: %s +actual: %s)\n     test query:\n%s\n    result diff:\n%s",
			color.CyanString("%v", len(expected)),
			color.CyanString("%v", len(actual)),
			color.CyanString("%v", query),
			color.CyanString("%v", diff.Slices(expected, actual)),
		)
	}

	return err
}

// CompareResponse compares database response rows using Gonkey's DB comparison
// rules and attaches the result index to every mismatch.
func CompareResponse(testName string, ignoreOrdering bool, query string, expected, actual []string, queryIndex int) ([]error, error) {
	if err := compareDbResponseLength(expected, actual, query); err != nil {
		return []error{models.NewDatabaseErrorWithIdentifier(queryIndex, "%s", err.Error())}, nil
	}
	expectedItems, err := toJSONArray(expected, "expected", testName)
	if err != nil {
		return nil, err
	}
	actualItems, err := toJSONArray(actual, "actual", testName)
	if err != nil {
		return nil, err
	}

	var errors []error
	for _, err := range compare.Compare(expectedItems, actualItems, compare.Params{IgnoreArraysOrdering: ignoreOrdering}) {
		errors = append(errors, models.NewDatabaseErrorWithIdentifier(queryIndex, "%s", err.Error()))
	}

	return errors, nil
}

func queryPostgresRows(ctx context.Context, dbQuery string, db *sql.DB) ([]string, error) {
	var dbResponse []string
	var jsonString string

	if idx := strings.IndexByte(dbQuery, ';'); idx >= 0 {
		dbQuery = dbQuery[:idx]
	}

	rows, err := db.QueryContext(ctx, fmt.Sprintf("SELECT row_to_json(rows) FROM (%s) rows;", dbQuery))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		err = rows.Scan(&jsonString)
		if err != nil {
			return nil, err
		}
		dbResponse = append(dbResponse, jsonString)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}

	return dbResponse, nil
}
