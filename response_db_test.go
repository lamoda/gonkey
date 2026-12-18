package gonkey

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestMySQLDatabaseChecks(t *testing.T) {
	t.Setenv("GONKEY_FILE_FILTER", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{}`)
	}))
	t.Cleanup(server.Close)

	textColumn := dbCheckResult{
		query:   "SELECT my_field FROM my_table WHERE id = 1",
		columns: []string{"my_field"},
		types:   []string{"VARCHAR"},
		values:  []driver.Value{[]byte("123456")},
	}

	t.Run("single database", func(t *testing.T) {
		db := openDBCheckStub(t, textColumn, dbCheckResult{
			query:   "SELECT id, my_field, details, note FROM my_table WHERE note IS NULL AND marker = 'a;b';",
			columns: []string{"id", "my_field", "details", "note"},
			types:   []string{"INT", "VARCHAR", "JSON", "TEXT"},
			values:  []driver.Value{[]byte("1"), []byte("123456"), []byte(`{"active":true}`), nil},
		})
		RunTests(t, server.URL, filepath.Join("testdata", "mysql-checks", "single.yaml"),
			WithSQL("mysql", db, MySQL, ""),
			WithDefaultStorage("mysql"),
		)
	})

	t.Run("mixed named databases", func(t *testing.T) {
		mysqlDB := openDBCheckStub(t, textColumn)
		postgresDB := openDBCheckStub(t, dbCheckResult{
			query:   "SELECT row_to_json(rows) FROM (SELECT my_field FROM my_table WHERE id = 1) rows;",
			columns: []string{"row_to_json"},
			types:   []string{"JSON"},
			values:  []driver.Value{[]byte(`{"my_field":"PostgreSQL"}`)},
		})
		RunTests(t, server.URL, "testdata/mysql-checks/multi.yaml", WithSQL("my_db", mysqlDB, MySQL, ""), WithSQL("postgres", postgresDB, Postgres, ""))
	})
}

type dbCheckStub struct {
	results []dbCheckResult
}

func openDBCheckStub(t *testing.T, results ...dbCheckResult) *sql.DB {
	t.Helper()
	stub := &dbCheckStub{results: results}
	db := sql.OpenDB(stub)
	t.Cleanup(func() {
		_ = db.Close()
		if !t.Failed() && len(stub.results) != 0 {
			t.Errorf("query was not executed: %s", stub.results[0].query)
		}
	})

	return db
}

func (d *dbCheckStub) Driver() driver.Driver                        { return d }
func (d *dbCheckStub) Connect(context.Context) (driver.Conn, error) { return d, nil }
func (d *dbCheckStub) Open(string) (driver.Conn, error)             { return d, nil }
func (d *dbCheckStub) Close() error                                 { return nil }
func (d *dbCheckStub) Begin() (driver.Tx, error)                    { return nil, errors.ErrUnsupported }
func (d *dbCheckStub) Prepare(string) (driver.Stmt, error)          { return nil, errors.ErrUnsupported }

func (d *dbCheckStub) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if len(d.results) == 0 {
		return nil, fmt.Errorf("unexpected query %q", query)
	}
	result := d.results[0]
	if query != result.query {
		if strings.HasPrefix(query, "SELECT row_to_json(") && !strings.HasPrefix(result.query, "SELECT row_to_json(") {
			return nil, errors.New("Error 1305: FUNCTION my_db.row_to_json does not exist")
		}

		return nil, fmt.Errorf("expected query %q, got %q", result.query, query)
	}
	d.results = d.results[1:]

	return &result, nil
}

type dbCheckResult struct {
	query   string
	columns []string
	types   []string
	values  []driver.Value
}

func (r *dbCheckResult) Columns() []string                           { return r.columns }
func (r *dbCheckResult) Close() error                                { return nil }
func (r *dbCheckResult) ColumnTypeDatabaseTypeName(index int) string { return r.types[index] }

func (r *dbCheckResult) Next(dest []driver.Value) error {
	if r.values == nil {
		return io.EOF
	}
	copy(dest, r.values)
	r.values = nil

	return nil
}

func TestSlices(t *testing.T) {
	tests := []struct {
		name     string
		expected []string
		actual   []string
		want     string
	}{
		{
			name:     "equal slices",
			expected: []string{"first", "second"},
			actual:   []string{"first", "second"},
			want:     " \"first\"\n \"second\"",
		},
		{
			name:     "inserted row",
			expected: []string{"first", "last"},
			actual:   []string{"first", "inserted", "last"},
			want:     " \"first\"\n+\"inserted\"\n \"last\"",
		},
		{
			name:     "deleted row",
			expected: []string{"first", "deleted", "last"},
			actual:   []string{"first", "last"},
			want:     " \"first\"\n-\"deleted\"\n \"last\"",
		},
		{
			name:     "replaced row",
			expected: []string{"first", "old", "last"},
			actual:   []string{"first", "new", "last"},
			want:     " \"first\"\n-\"old\"\n+\"new\"\n \"last\"",
		},
		{
			name:   "empty expected",
			actual: []string{"actual"},
			want:   "+\"actual\"",
		},
		{
			name:     "empty actual",
			expected: []string{"expected"},
			want:     "-\"expected\"",
		},
		{
			name: "both empty",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := diffRows(test.expected, test.actual); got != test.want {
				t.Errorf("diffRows() = %q, want %q", got, test.want)
			}
		})
	}
}
