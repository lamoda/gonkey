package response_db

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/lamoda/gonkey/v2/checker"
)

// NewKeyValueChecker reads dbQuery as a string key. A missing key yields no rows.
// A present key yields one JSON object with a string field named value.
func NewKeyValueChecker(get func(context.Context, string) (string, error), missing error) checker.CheckerInterface {
	return &ResponseDbChecker{query: func(ctx context.Context, key string) ([]string, error) {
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
