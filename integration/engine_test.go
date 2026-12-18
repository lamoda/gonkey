package integration_test

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/fixtures/postgres"
	pgxStorage "github.com/lamoda/gonkey/v2/storage/pgx"
	"github.com/lamoda/gonkey/v2/variables"
)

func TestFixtureEngine(t *testing.T) {
	db := openPostgres(t)
	execFixtureSQL(t, db, `
 CREATE TABLE IF NOT EXISTS engine_customer(
 customer_key bigint GENERATED ALWAYS AS IDENTITY (START WITH 9007199254740993) PRIMARY KEY,
 token uuid NOT NULL, note text, payload jsonb, created date NOT NULL);
 CREATE TABLE IF NOT EXISTS engine_order(owner bigint REFERENCES engine_customer, token uuid NOT NULL)`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var path string
		if err := db.QueryRowContext(r.Context(), "SELECT '/' || customer_key || '/' || token FROM engine_customer").Scan(&path); err != nil {
			t.Error(err)
		}
		if path != r.URL.Path {
			t.Errorf("got %s, want %s", r.URL.Path, path)
		}
		_, _ = w.Write([]byte(path))
	}))
	defer srv.Close()
	const dir = "fixtures/engine"
	t.Run("sql", func(t *testing.T) {
		gonkey.RunTests(t, srv.URL, "cases/engine.yaml", gonkey.WithSQL("pg", db, fixtures.Postgres, dir), gonkey.WithDefaultStorage("pg"))
		checkFixtureRollback(t, db, postgres.New(db, dir, false))
	})
	t.Run("pgx", func(t *testing.T) {
		ctx := t.Context()
		pool := openPGX(t, ctx)
		loader := pgxStorage.NewLoader(ctx, pool, dir, false)
		gonkey.RunTests(t, srv.URL, "cases/engine.yaml", gonkey.WithStorage("pg", gonkey.Storage{
			Fixtures: loader,
			Checker:  pgxStorage.NewChecker(ctx, pool),
		}), gonkey.WithDefaultStorage("pg"))
		checkFixtureRollback(t, db, loader)
	})
}

func checkFixtureRollback(t *testing.T, db *sql.DB, loader fixtures.Loader) {
	t.Helper()
	for _, tc := range []struct {
		name, file         string
		conflict, omitNote bool
		want               []string
	}{
		{name: "missing field", file: "invalid", want: []string{"invalid.yaml", "missing", "nonexistent"}},
		{name: "export conflict", file: "customer", conflict: true, want: []string{"customer.yaml", "customerId", "already exists"}},
		{name: "undefined variable", file: "customer", omitNote: true, want: []string{"customer.yaml", "engine_customer", "record 1", "note", "not defined"}},
		{name: "unknown record", file: "bad_reference", want: []string{"bad_reference.yaml", "engine_order", "$unknown.customer_key", "not defined"}},
		{name: "database rejection", file: "bad_insert", want: []string{"bad_insert.yaml", "engine_order", "token"}},
	} {
		t.Run("rollback/"+tc.name, func(t *testing.T) {
			// Loading engine_customer truncates the referencing table via CASCADE.
			// This exact row must survive even when a later fixture fails.
			marker := uuid.NewV4().String()
			if _, err := db.ExecContext(t.Context(), "INSERT INTO engine_order(token) VALUES ($1)", marker); err != nil {
				t.Fatal(err)
			}
			vars := variables.New()
			vars.Load(map[string]string{
				"token": uuid.NewV4().String(), "active": "true", "amount": "1", "optional": "unused",
			})
			if !tc.omitNote {
				vars.Set("note", "rollback")
			}
			if tc.conflict {
				vars.Set("customerId", "original")
			}
			before := vars.Len()
			err := fixtures.LoadWithVariables(loader, []string{tc.file}, vars)
			if err == nil {
				t.Fatal("expected fixture load to fail")
			}
			for _, part := range tc.want {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("expected %q in %v", part, err)
				}
			}
			if got, ok := vars.Get("customerId"); ok != tc.conflict || (ok && got != "original") || vars.Len() != before {
				t.Error("failed load changed test variables")
			}
			var retained bool
			err = db.QueryRowContext(t.Context(), "SELECT EXISTS (SELECT FROM engine_order WHERE token=$1)", marker).Scan(&retained)
			if err != nil || !retained {
				t.Fatalf("expected original order after rollback, got %t (%v)", retained, err)
			}
		})
	}
}
