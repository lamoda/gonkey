package integration_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	"github.com/lamoda/gonkey/v2"
	clickhouseStorage "github.com/lamoda/gonkey/v2/storage/clickhouse"
)

func TestClickHouseFixturesAndChecker(t *testing.T) {
	nativeDSN := storageEnv(t, "GONKEY_TEST_CLICKHOUSE_DSN")
	t.Run("native", func(t *testing.T) {
		runClickHouseFixturesAndChecker(t, nativeDSN)
	})

	if httpDSN := os.Getenv("GONKEY_TEST_CLICKHOUSE_HTTP_DSN"); httpDSN != "" {
		t.Run("http", func(t *testing.T) {
			runClickHouseFixturesAndChecker(t, httpDSN)
		})
	}
}

func runClickHouseFixturesAndChecker(t *testing.T, dsn string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	options, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	db, err := clickhouse.Open(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	for _, query := range []string{
		`CREATE TABLE IF NOT EXISTS clickhouse_users (
			id UInt64,
			name String DEFAULT concat('user-', toString(id)),
			tags Array(String),
			note Nullable(String)
		) ENGINE = MergeTree ORDER BY id`,
		"CREATE TABLE IF NOT EXISTS clickhouse_empty (id UInt64) ENGINE = Memory",
		"INSERT INTO clickhouse_users (id) VALUES (99)",
		"INSERT INTO clickhouse_empty VALUES (99)",
	} {
		if err := db.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	server := newServer()
	defer server.Close()
	gonkey.RunTests(t, server.URL, "cases/clickhouse",
		gonkey.WithStorage("clickhouse", gonkey.Storage{
			Fixtures: clickhouseStorage.NewLoader(ctx, db, "fixtures/clickhouse", false),
			Checker:  clickhouseStorage.NewChecker(ctx, db),
		}),
		gonkey.WithDefaultStorage("clickhouse"),
	)
}
