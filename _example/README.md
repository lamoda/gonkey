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

`checkers/README.md` demonstrates response body and header checks, SQL database
checks, PostgreSQL fixtures and checks with pgx, the optional OpenAPI checker,
and Aerospike/Mongo check configuration.
Run `cd checkers && make test` to start PostgreSQL, MySQL, MongoDB, and Aerospike with
Docker Compose and execute the full integration example. The separate
[`mongo`](mongo) example also demonstrates loading MongoDB fixtures.

`tests/request_from_file_test.go` shows how to load a YAML scenario whose
request and expected response bodies live in separate JSON files. The example
also demonstrates overriding a value inside an array with `overrideParams`.

[`tests/variable_functions_test.go`](tests/variable_functions_test.go) registers
two Go functions that are called from [YAML scenarios](tests/scenarios/variable-functions).
`$generateUUID4()` supplies a request ID for a header check, and
`$unixTimestamp()` supplies a number for the JSON request and expected response.

```sh
GOWORK=off go test ./tests -run '^TestVariableFunctions$' -v
```
