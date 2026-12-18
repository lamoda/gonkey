package pgx

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/fixtures/postgres"
)

// Beginner starts pgx transactions. Both *pgx.Conn and *pgxpool.Pool implement it.
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// NewLoader loads PostgreSQL fixtures through db using ctx for database operations.
func NewLoader(ctx context.Context, db Beginner, location string, debug bool, opts ...postgres.Option) fixtures.Loader {
	return postgres.NewWithTransaction(func() (postgres.Transaction, error) {
		tx, err := db.Begin(ctx)
		if err != nil {
			return nil, err
		}

		return transaction{ctx: ctx, tx: tx}, nil
	}, location, debug, opts...)
}

type transaction struct {
	ctx context.Context
	tx  pgx.Tx
}

func (tx transaction) Exec(query string) error {
	_, err := tx.tx.Exec(tx.ctx, query)

	return err
}

func (tx transaction) Query(query string) (postgres.Rows, error) {
	return tx.QueryArgs(query)
}
func (tx transaction) QueryArgs(query string, args ...any) (postgres.Rows, error) {
	rows, err := tx.tx.Query(tx.ctx, query, append([]any{pgx.QueryExecModeExec}, args...)...)
	if err != nil {
		return nil, err
	}

	return fixtureRows{rows}, nil
}

func (tx transaction) Commit() error {
	return tx.tx.Commit(tx.ctx)
}

func (tx transaction) Rollback() error {
	return tx.tx.Rollback(tx.ctx)
}

type fixtureRows struct {
	pgx.Rows
}

func (rows fixtureRows) Close() error {
	rows.Rows.Close()

	return rows.Err()
}
