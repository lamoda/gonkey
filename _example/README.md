# Fixture loader example tests

This standalone Go module exercises the MySQL, PostgreSQL, and multi-database
fixture loaders through their public APIs. `sqlmock` checks the SQL and
transaction sequence without requiring database servers.

Run from this directory:

```sh
GOWORK=off go test ./...
```

The cases correspond to the loader scenarios in `fixtures/mysql/mysql_test.go`,
`fixtures/postgres/postgres_test.go`, and `fixtures/multidb/multidb_test.go`.

`tests/request_from_file_test.go` shows how to load a YAML scenario whose
request and expected response bodies live in separate JSON files. The example
also demonstrates overriding a value inside an array with `overrideParams`.
