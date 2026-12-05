package response_db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fatih/color"
	"github.com/kylelemons/godebug/pretty"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/compare"
	"github.com/lamoda/gonkey/v2/models"
)

type ResponseDbChecker struct {
	db *sql.DB
}

func NewChecker(dbConnect *sql.DB) checker.CheckerInterface {
	return &ResponseDbChecker{
		db: dbConnect,
	}
}

func (c *ResponseDbChecker) Check(t models.TestInterface, result *models.Result) ([]error, error) {
	var errors []error
	queryIndex := len(result.DatabaseResult)
	errs, err := c.check(t.GetName(), t.IgnoreDbOrdering(), t, result, queryIndex)
	if err != nil {
		return nil, err
	}
	errors = append(errors, errs...)

	for _, dbCheck := range t.GetDatabaseChecks() {
		queryIndex = len(result.DatabaseResult)
		errs, err := c.check(t.GetName(), t.IgnoreDbOrdering(), dbCheck, result, queryIndex)
		if err != nil {
			return nil, err
		}
		errors = append(errors, errs...)
	}

	return errors, nil
}

func (c *ResponseDbChecker) check(
	testName string,
	ignoreOrdering bool,
	t models.DatabaseCheck,
	result *models.Result,
	queryIndex int,
) ([]error, error) {
	var errors []error

	if t.DbQueryString() == "" && t.DbResponseJson() == nil {
		return errors, nil
	}

	if t.DbQueryString() == "" {
		return nil, fmt.Errorf("DB query not found for test \"%s\"", testName)
	}

	if t.DbResponseJson() == nil {
		return nil, fmt.Errorf("expected DB response not found for test \"%s\"", testName)
	}

	actualDbResponse, err := newQuery(t.DbQueryString(), c.db)
	if err != nil {
		return nil, err
	}

	result.DatabaseResult = append(
		result.DatabaseResult,
		models.DatabaseResult{Query: t.DbQueryString(), Response: actualDbResponse},
	)

	if err := compareDbResponseLength(t.DbResponseJson(), actualDbResponse, t.DbQueryString()); err != nil {
		errors = append(errors, models.NewDatabaseErrorWithIdentifier(queryIndex, "%s", err.Error()))

		return errors, nil
	}
	expectedItems, err := toJSONArray(t.DbResponseJson(), "expected", testName)
	if err != nil {
		return nil, err
	}
	actualItems, err := toJSONArray(actualDbResponse, "actual", testName)
	if err != nil {
		return nil, err
	}

	errs := compare.Compare(expectedItems, actualItems, compare.Params{
		IgnoreArraysOrdering: ignoreOrdering,
	})

	for _, err := range errs {
		errors = append(errors, models.NewDatabaseErrorWithIdentifier(queryIndex, "%s", err.Error()))
	}

	return errors, nil
}

func toJSONArray(items []string, qual, testName string) ([]interface{}, error) {
	itemJSONs := make([]interface{}, 0, len(items))
	for i, row := range items {
		var itemJSON interface{}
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

func compareDbResponseLength(expected, actual []string, query interface{}) error {
	var err error

	if len(expected) != len(actual) {
		err = fmt.Errorf(
			"quantity of items in database do not match (-expected: %s +actual: %s)\n     test query:\n%s\n    result diff:\n%s",
			color.CyanString("%v", len(expected)),
			color.CyanString("%v", len(actual)),
			color.CyanString("%v", query),
			color.CyanString("%v", pretty.Compare(expected, actual)),
		)
	}

	return err
}

func newQuery(dbQuery string, db *sql.DB) ([]string, error) {
	var dbResponse []string
	var jsonString string

	if idx := strings.IndexByte(dbQuery, ';'); idx >= 0 {
		dbQuery = dbQuery[:idx]
	}

	rows, err := db.Query(fmt.Sprintf("SELECT row_to_json(rows) FROM (%s) rows;", dbQuery))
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
