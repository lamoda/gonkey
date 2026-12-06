package mongo

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/models"
)

// Checker verifies MongoDB documents. dbQuery is an Extended JSON object with
// "database", "collection", and optional "filter" fields, for example:
// {"database":"app","collection":"users","filter":{"active":true}}.
type Checker struct {
	client *Client
}

func NewChecker(client *Client) checker.CheckerInterface {
	return &Checker{client: client}
}

func (c *Checker) Check(t models.TestInterface, result *models.Result) ([]error, error) {
	var mismatches []error
	checks := append([]models.DatabaseCheck{t}, t.GetDatabaseChecks()...)
	for _, dbCheck := range checks {
		if dbCheck.DbQueryString() == "" && dbCheck.DbResponseJson() == nil {
			continue
		}

		if dbCheck.DbQueryString() == "" {
			return nil, fmt.Errorf("DB query not found for test %q", t.GetName())
		}

		if dbCheck.DbResponseJson() == nil {
			return nil, fmt.Errorf("expected DB response not found for test %q", t.GetName())
		}

		var query struct {
			Database   string `bson:"database"`
			Collection string `bson:"collection"`
			Filter     bson.M `bson:"filter"`
		}

		if err := bson.UnmarshalExtJSON([]byte(dbCheck.DbQueryString()), false, &query); err != nil {
			return nil, fmt.Errorf("invalid MongoDB dbQuery for test %q: %w", t.GetName(), err)
		}

		if query.Database == "" || query.Collection == "" {
			return nil, fmt.Errorf("MongoDB dbQuery for test %q must contain database and collection", t.GetName())
		}

		if query.Filter == nil {
			query.Filter = bson.M{}
		}

		collection := c.client.Database(query.Database).Collection(query.Collection)
		cursor, err := collection.Find(context.Background(), query.Filter)
		if err != nil {
			return nil, err
		}

		var documents []bson.M
		if err := cursor.All(context.Background(), &documents); err != nil {
			_ = cursor.Close(context.Background())

			return nil, err
		}
		_ = cursor.Close(context.Background())

		actual := make([]string, 0, len(documents))
		for _, document := range documents {
			row, err := bson.MarshalExtJSON(document, false, false)
			if err != nil {
				return nil, err
			}
			actual = append(actual, string(row))
		}

		queryIndex := len(result.DatabaseResult)
		result.DatabaseResult = append(result.DatabaseResult, models.DatabaseResult{Query: dbCheck.DbQueryString(), Response: actual})
		errs, err := response_db.CompareResponse(
			t.GetName(), t.IgnoreDbOrdering(), dbCheck.DbQueryString(), dbCheck.DbResponseJson(), actual, queryIndex,
		)

		if err != nil {
			return nil, err
		}

		mismatches = append(mismatches, errs...)
	}

	return mismatches, nil
}
