package gonkey

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/lamoda/gonkey/v2/compare"
	"github.com/lamoda/gonkey/v2/internal/color"
)

type sqlChecker struct {
	query func(context.Context, string) ([]string, error)
}

func NewPostgresChecker(dbConnect *sql.DB) Checker {
	return newSQLChecker(dbConnect, Postgres)
}

func newSQLChecker(db *sql.DB, dbType SQLDialect) *sqlChecker {
	queryRows := queryPostgresRows
	if dbType == MySQL {
		queryRows = queryMySQLRows
	}

	return &sqlChecker{query: func(ctx context.Context, query string) ([]string, error) {
		return queryRows(ctx, query, db)
	}}
}

// NewQueryChecker runs queries with the assertion deadline while preserving
// the adapter context's values, cancellation and earlier deadline.
func NewQueryChecker(base context.Context, query func(context.Context, string) ([]string, error)) Checker {
	return &sqlChecker{query: func(ctx context.Context, q string) ([]string, error) {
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
	t *Test,
	result *Result,
	query func(context.Context, string) ([]string, error),
) ([]error, error) {
	c := sqlChecker{query: query}

	return c.CheckContext(ctx, t, result)
}

func (c *sqlChecker) Check(t *Test, result *Result) ([]error, error) {
	return c.CheckContext(context.Background(), t, result)
}

func (c *sqlChecker) CheckContext(ctx context.Context, t *Test, result *Result) ([]error, error) {
	var mismatches []error
	for _, dbCheck := range t.AllDatabaseChecks() {
		if dbCheck.Eventually != nil {
			errs, err := checkDatabase(ctx, c, t, result, dbCheck)
			if err != nil {
				return nil, err
			}
			mismatches = append(mismatches, errs...)

			continue
		}
		queryIndex := len(result.DatabaseResult)
		errs, err := c.check(ctx, t.Name, t.ComparisonParams.IgnoreDbOrdering, dbCheck, result, queryIndex)
		if err != nil {
			return nil, err
		}
		mismatches = append(mismatches, errs...)
	}

	return mismatches, nil
}

func (c *sqlChecker) check(
	ctx context.Context, testName string,
	ignoreOrdering bool,
	t DatabaseCheck,
	result *Result,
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
		DatabaseResult{Query: t.Query, Response: actualDbResponse},
	)

	return compareResponse(testName, ignoreOrdering, t.Query, t.Response, actualDbResponse, queryIndex)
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
			color.CyanString("%v", diffRows(expected, actual)),
		)
	}

	return err
}

// compareResponse compares database response rows using Gonkey's DB comparison
// rules and attaches the result index to every mismatch.
func compareResponse(testName string, ignoreOrdering bool, query string, expected, actual []string, queryIndex int) ([]error, error) {
	if err := compareDbResponseLength(expected, actual, query); err != nil {
		return []error{newDatabaseErrorWithIdentifier(queryIndex, "%s", err.Error())}, nil
	}
	expectedItems, err := toJSONArray(expected, "expected", testName)
	if err != nil {
		return nil, err
	}
	actualItems, err := toJSONArray(actual, "actual", testName)
	if err != nil {
		return nil, err
	}

	var mismatches []error
	for _, err := range compare.Compare(expectedItems, actualItems, compare.Params{IgnoreArraysOrdering: ignoreOrdering}) {
		mismatches = append(mismatches, newDatabaseErrorWithIdentifier(queryIndex, "%s", err.Error()))
	}

	return mismatches, nil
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

// NewKeyValueChecker reads dbQuery as a string key. A missing key yields no rows.
// A present key yields one JSON object with a string field named value.
func NewKeyValueChecker(get func(context.Context, string) (string, error), missing error) Checker {
	return &sqlChecker{query: func(ctx context.Context, key string) ([]string, error) {
		value, err := get(ctx, key)
		if err != nil {
			if errors.Is(err, missing) {
				return nil, nil
			}

			return nil, err
		}
		row, err := json.Marshal(map[string]string{"value": value})
		if err != nil {
			return nil, err
		}

		return []string{string(row)}, nil
	}}
}

func queryMySQLRows(ctx context.Context, query string, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}

	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	row := make(map[string]any, len(columns))
	var response []string
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, column := range columns {
			row[column.Name()] = mysqlJSONValue(values[i], column.DatabaseTypeName())
		}
		data, err := json.Marshal(row)
		if err != nil {
			return nil, err
		}
		response = append(response, string(data))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return response, nil
}

func mysqlJSONValue(value any, dbType string) any {
	var text string
	switch v := value.(type) {
	case []byte:
		text = string(v)
	case string:
		text = v
	default:
		return value
	}

	// MySQL drivers can return text, numbers and JSON as bytes.
	switch strings.TrimPrefix(dbType, "UNSIGNED ") {
	case "JSON":
		return json.RawMessage(text)
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "BIGINT", "YEAR", "FLOAT", "DOUBLE", "DECIMAL":
		return json.Number(text)
	case "BINARY", "VARBINARY", "TINYBLOB", "BLOB", "MEDIUMBLOB", "LONGBLOB", "BIT", "GEOMETRY":
		return value
	default:
		return text
	}
}
