package gonkey

import (
	"database/sql"
	"strings"

	"github.com/lamoda/gonkey/v2/fixtures/postgres"
)

// SQLDialect selects the SQL fixture and query implementation.
type SQLDialect int

const (
	Postgres SQLDialect = iota
	MySQL
)

// FixtureLoader loads the requested fixtures as a single batch.
type FixtureLoader interface{ Load(names []string) error }

func newFixtureLoader(db *sql.DB, dialect SQLDialect, dir string, debug bool) FixtureLoader {
	dir = strings.TrimRight(dir, "/")
	if dialect == MySQL {
		return newMySQLLoader(db, dir, debug)
	}

	return postgres.New(db, dir, debug)
}
