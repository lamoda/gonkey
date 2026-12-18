package aerospike

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	aerospikeClient "github.com/aerospike/aerospike-client-go/v5"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/models"
)

// Checker verifies Aerospike records. dbQuery is a JSON object containing
// "set" and "key", for example: {"set":"users","key":"user-1"}.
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
	return response_db.CheckRows(ctx, t, result, func(_ context.Context, raw string) ([]string, error) {
		var query struct {
			Set string `json:"set"`
			Key any    `json:"key"`
		}

		if err := json.Unmarshal([]byte(raw), &query); err != nil {
			return nil, fmt.Errorf("invalid Aerospike dbQuery for test %q: %w", t.Name, err)
		}

		if query.Set == "" || query.Key == nil {
			return nil, fmt.Errorf("aerospike dbQuery for test %q must contain set and key", t.Name)
		}

		key, err := aerospikeClient.NewKey(c.client.namespace, query.Set, query.Key)
		if err != nil {
			return nil, err
		}

		record, getErr := c.client.Get(nil, key)
		if getErr != nil && !errors.Is(getErr, aerospikeClient.ErrKeyNotFound) {
			return nil, getErr
		}

		var actual []string
		if record != nil {
			row, err := json.Marshal(record.Bins)
			if err != nil {
				return nil, err
			}
			actual = []string{string(row)}
		}

		return actual, nil
	})
}
