# Checker examples

Run the complete integration example from this directory:

```sh
make test
```

The Makefile starts PostgreSQL, MySQL, MongoDB, and Aerospike with Docker Compose,
runs the checker examples, and removes the containers afterwards. The examples
connect to localhost ports 54330, 33080, 27028, and 3001 respectively.

Gonkey adds the response body and response header checkers automatically. Add
`response` to compare a response body and `responseHeaders` to compare headers:

```yaml
- name: response body and headers
  method: GET
  path: /health
  response:
    200: '{"status":"ok"}'
  responseHeaders:
    200:
      Content-Type: application/json
```

When `RunWithTestingParams.DB` is set, Gonkey also adds the SQL database
checker. It runs `dbQuery` after the request and compares the returned rows
with `dbResponse`:

```yaml
- name: SQL database state
  method: POST
  path: /users
  request: '{"name":"Ada"}'
  response:
    201: '{"id":42}'
  dbQuery: 'SELECT id, name FROM users WHERE id = 42'
  dbResponse:
    - '{"id":42,"name":"Ada"}'
```

The multi-database runner uses the same checks with a `dbName` on each entry in
`dbChecks`. The Docker Compose run executes both single-database and named
multi-database SQL examples.

## MySQL

`TestMySQLDatabaseChecker` uses `fixtures.Mysql` and a temporary table to run
the [`dbQuery` scenario](cases/mysql/rows.yaml) and the
[`dbChecks` scenario](cases/mysql-multidb/rows.yaml). Set `CHECKER_MYSQL_DSN` to
connect to a different MySQL test database.

## PostgreSQL with pgx

`TestPGXDatabaseChecker` uses a single `pgxpool.Pool` for
`pgxStorage.NewLoader` and `pgxStorage.NewChecker`. It loads
[PostgreSQL fixtures](fixtures/pgx/users.yaml) with a row reference and runs
both `dbQuery` and `dbChecks` from the [scenario](cases/pgx/users.yaml).

Run the pgx example on its own with PostgreSQL:

```sh
docker compose -f compose.yml up -d --wait postgres
GOWORK=off go test -v -run '^TestPGXDatabaseChecker$' .
docker compose -f compose.yml down
```

Set `CHECKER_POSTGRES_DSN` to connect to a different test database.

## OpenAPI response schema

The OpenAPI 2 checker is an optional module. Add the module to the application,
then pass it through `RunWithTestingParams.Checkers`. The normal body and
header checkers continue to run as well:

```go
import (
	"github.com/lamoda/gonkey/v2/checker"
	openapiCompliance "github.com/lamoda/gonkey/v2/checker/addons/openapi2_compliance"
	"github.com/lamoda/gonkey/v2/runner"
)

schemaChecker := openapiCompliance.NewChecker("checkers/openapi.yaml")
runner.RunWithTesting(t, &runner.RunWithTestingParams{
    Server:   server,
    TestsDir: "checkers/cases",
    Checkers: []checker.CheckerInterface{schemaChecker},
})
```

The corresponding response shape is declared in [openapi.yaml](openapi.yaml).
The OpenAPI checker validates the response body against the schema for the
request path, method, and status code.

## Aerospike

Pass the Aerospike checker in `Checkers` along with the regular runner
configuration:

```go
import (
	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/runner"
	aerospikeStorage "github.com/lamoda/gonkey/v2/storage/aerospike"
)

storage := aerospikeStorage.New(client, "test")
runner.RunWithTesting(t, &runner.RunWithTestingParams{
    Server:   server,
    TestsDir: "checkers/cases",
    Checkers: []checker.CheckerInterface{aerospikeStorage.NewChecker(storage)},
})
```

Its `dbQuery` selects a record by set and key. The checker compares its bins
with the expected JSON object in `dbResponse`:

```yaml
dbChecks:
  - dbQuery: '{"set":"users","key":"user-1"}'
    dbResponse:
      - '{"name":"Ada","active":true}'
```

## MongoDB

The [MongoDB example](../mongo) includes a running fixture loader and checker.
Its `dbQuery` is Extended JSON with a database, collection, and optional filter:

```yaml
dbChecks:
  - dbQuery: '{"database":"app","collection":"users","filter":{"active":true}}'
    dbResponse:
      - '{"_id":1,"name":"Ada","active":true}'
```

The example registers `mongoStorage.NewChecker(mongoStorage.New(client))` in
`RunWithTestingParams.Checkers` and compares all matching documents.
