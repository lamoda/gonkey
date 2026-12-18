package clickhouse

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
)

// Querier runs ClickHouse queries. clickhouse.Conn implements it.
type Querier interface {
	Query(ctx context.Context, query string, args ...any) (driver.Rows, error)
}

// NewChecker checks ClickHouse query results using the standard Gonkey database comparison.
func NewChecker(ctx context.Context, db Querier) checker.CheckerInterface {
	return response_db.NewCheckerWithContextQuery(ctx, func(ctx context.Context, query string) ([]string, error) {
		rows, err := db.Query(ctx, query)
		if err != nil {
			return nil, err
		}
		defer func() { _ = rows.Close() }()

		return jsonRows(rows)
	})
}

func jsonRows(rows driver.Rows) ([]string, error) {
	columns := rows.ColumnTypes()
	destinations := make([]any, len(columns))
	values := make([]reflect.Value, len(columns))
	for i, column := range columns {
		destination := reflect.New(column.ScanType())
		destinations[i] = destination.Interface()
		values[i] = destination.Elem()
	}

	row := make(map[string]any, len(columns))
	var result []string
	for rows.Next() {
		if err := rows.Scan(destinations...); err != nil {
			return nil, fmt.Errorf("scan ClickHouse row: %w", err)
		}
		for i, column := range columns {
			row[column.Name()] = values[i].Interface()
		}
		data, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("encode ClickHouse row as JSON: %w", err)
		}
		result = append(result, string(data))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}
