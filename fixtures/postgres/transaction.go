package postgres

import "database/sql"

// Transaction is the subset of PostgreSQL transaction operations used to load fixtures.
type Transaction interface {
	Exec(query string) error
	Query(query string) (Rows, error)
	Commit() error
	Rollback() error
}

// Rows is the result of a fixture insertion with RETURNING.
type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close() error
}

func New(db *sql.DB, location string, debug bool, opts ...Option) *LoaderPostgres {
	return NewWithTransaction(func() (Transaction, error) {
		tx, err := db.Begin()
		if err != nil {
			return nil, err
		}

		return sqlTransaction{tx}, nil
	}, location, debug, opts...)
}

// NewWithTransaction creates a fixture loader that starts a transaction using begin.
func NewWithTransaction(begin func() (Transaction, error), location string, debug bool, opts ...Option) *LoaderPostgres {
	loader := &LoaderPostgres{begin: begin, location: location, debug: debug}
	for _, opt := range opts {
		opt(loader)
	}

	return loader
}

type sqlTransaction struct {
	*sql.Tx
}

func (tx sqlTransaction) Exec(query string) error {
	_, err := tx.Tx.Exec(query)

	return err
}

func (tx sqlTransaction) Query(query string) (Rows, error) {
	return tx.Tx.Query(query) //nolint:rowserrcheck // loadTable checks Rows.Err after iteration.
}

func (tx sqlTransaction) QueryArgs(query string, args ...any) (Rows, error) {
	return tx.Tx.Query(query, args...) //nolint:rowserrcheck // insert checks Rows.Err.
}
