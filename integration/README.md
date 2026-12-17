# Integration tests

Run from the repository root with Go and Docker Compose installed.

```sh
make test-integration
```

The target starts eight services in an isolated Compose project, waits for their
health checks, and runs the Go tests. It publishes random ports on loopback
and removes the containers, network, and volumes on exit. GitHub Actions runs
the same target in a separate Linux job. Run `make test` for the regular suite
without Docker.

| Storage | Coverage |
| --- | --- |
| PostgreSQL via `database/sql` | SQL fixtures and `dbQuery` |
| PostgreSQL via `pgx` | SQL fixtures with row references, `dbQuery`, and `dbChecks` |
| MySQL | SQL fixtures, typed row checks, and named `dbChecks` |
| ClickHouse | YAML fixtures and typed checks over the native and HTTP protocols |
| MongoDB | Document fixtures, HTTP readback, and `dbChecks` |
| Kafka | Keyed input published before HTTP and processed event observed on a separate topic |
| Aerospike | Record fixtures and `dbChecks` |
| Redis | Strings, sets, hashes, lists, sorted sets, TTL, and logical database isolation |
| Valkey | The same fixture coverage and HTTP readback |

[`TestAllStorageFixtures`](all_storages_test.go) uses `fixturesWithDb` in one
scenario to load six services, including PostgreSQL through both
`database/sql` and pgx. A single HTTP response verifies the data read back from
each connection. The HTTP checker scenarios also cover headers and OpenAPI 2.

## PostgreSQL with pgx

[`TestPGXDatabaseChecker`](checkers_test.go) passes a single `pgxpool.Pool` to
both `pgxStorage.NewLoader` and `pgxStorage.NewChecker`. It loads
[fixtures with a row reference](fixtures/pgx/users.yaml) and executes the
[scenario](cases/pgx/users.yaml).

To run only this test against an existing disposable PostgreSQL database, set
`GONKEY_TEST_POSTGRES_DSN` to its connection string and run the command below
from the repository root. The fixture loader clears the test tables.

```sh
cd integration
GOWORK=off go test -count=1 -v -run '^TestPGXDatabaseChecker$' .
```

## ClickHouse

[`TestClickHouseFixturesAndChecker`](clickhouse_test.go) checks fixture inheritance,
table resets, omitted fields with defaults, and typed query results. To run it
against an existing disposable ClickHouse database named `gonkey_test`, set
`GONKEY_TEST_CLICKHOUSE_DSN` and optionally `GONKEY_TEST_CLICKHOUSE_HTTP_DSN`.

```sh
cd integration
GOWORK=off go test -count=1 -v -run '^TestClickHouseFixturesAndChecker$' .
```

## Redis and Valkey

[`TestKeyValueFixtures`](key_value_test.go) runs the same fixture scenario with
both loaders. To run it against existing disposable servers, set
`GONKEY_TEST_REDIS_ADDR` and `GONKEY_TEST_VALKEY_ADDR` to their `host:port`
addresses. The fixture loaders clear the logical databases named in the
fixtures.

```sh
cd integration
GOWORK=off go test -count=1 -v -run '^TestKeyValueFixtures$' .
```

## Kafka

To run against a disposable plaintext broker, set `GONKEY_TEST_KAFKA_ADDR` to
its advertised host and port. The test creates two uniquely named topics and
deletes them after the run.

```sh
cd integration
GOWORK=off go test -count=1 -v -run '^TestKafkaPublishAndExpect$' .
```
