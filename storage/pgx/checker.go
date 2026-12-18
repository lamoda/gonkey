package pgx

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
)

// Querier runs pgx queries. Both *pgx.Conn and *pgxpool.Pool implement it.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// NewChecker checks PostgreSQL query results through db using ctx for database operations.
func NewChecker(ctx context.Context, db Querier) checker.CheckerInterface {
	return response_db.NewCheckerWithContextQuery(ctx, func(ctx context.Context, query string) ([]string, error) {
		query = strings.TrimSuffix(strings.TrimSpace(query), ";")
		sql := fmt.Sprintf("SELECT row_to_json(rows) FROM (\n%s\n) rows", query)
		rows, err := db.Query(ctx, sql, pgx.QueryExecModeExec)
		if err != nil {
			return nil, err
		}

		return pgx.CollectRows(rows, pgx.RowTo[string])
	})
}
