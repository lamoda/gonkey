package aerospike

import (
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
			Set string `json:"set"`
			Key any    `json:"key"`
		}

		if err := json.Unmarshal([]byte(dbCheck.DbQueryString()), &query); err != nil {
			return nil, fmt.Errorf("invalid Aerospike dbQuery for test %q: %w", t.GetName(), err)
		}

		if query.Set == "" || query.Key == nil {
			return nil, fmt.Errorf("aerospike dbQuery for test %q must contain set and key", t.GetName())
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

		queryIndex := len(result.DatabaseResult)
		result.DatabaseResult = append(result.DatabaseResult, models.DatabaseResult{Query: dbCheck.DbQueryString(), Response: actual})
		errs, compareErr := response_db.CompareResponse(
			t.GetName(), t.IgnoreDbOrdering(), dbCheck.DbQueryString(), dbCheck.DbResponseJson(), actual, queryIndex,
		)

		if compareErr != nil {
			return nil, compareErr
		}
		mismatches = append(mismatches, errs...)
	}

	return mismatches, nil
}
