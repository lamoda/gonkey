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

func (c *Checker) Check(t *models.Test, result *models.Result) ([]error, error) {
	return c.CheckContext(context.Background(), t, result)
}

func (c *Checker) CheckContext(ctx context.Context, t *models.Test, result *models.Result) ([]error, error) {
	return response_db.CheckRows(ctx, t, result, func(ctx context.Context, raw string) ([]string, error) {
		var query struct {
			Database   string `bson:"database"`
			Collection string `bson:"collection"`
			Filter     bson.M `bson:"filter"`
		}

		if err := bson.UnmarshalExtJSON([]byte(raw), false, &query); err != nil {
			return nil, fmt.Errorf("invalid MongoDB dbQuery for test %q: %w", t.Name, err)
		}

		if query.Database == "" || query.Collection == "" {
			return nil, fmt.Errorf("MongoDB dbQuery for test %q must contain database and collection", t.Name)
		}

		if query.Filter == nil {
			query.Filter = bson.M{}
		}

		collection := c.client.Database(query.Database).Collection(query.Collection)
		cursor, err := collection.Find(ctx, query.Filter)
		if err != nil {
			return nil, err
		}

		var documents []bson.M
		if err := cursor.All(ctx, &documents); err != nil {
			_ = cursor.Close(ctx)

			return nil, err
		}
		_ = cursor.Close(ctx)

		actual := make([]string, 0, len(documents))
		for _, document := range documents {
			row, err := bson.MarshalExtJSON(document, false, false)
			if err != nil {
				return nil, err
			}
			actual = append(actual, string(row))
		}

		return actual, nil
	})
}
