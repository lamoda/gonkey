# Gonkey: testing automation tool

[View Russian version of this file here](README-ru.md)

Gonkey will test your services using their API. It can bomb the service with prepared requests and check the responses. Test scenarios are described in YAML-files.

Capabilities:

- works with REST/JSON API
- tests service API for compliance with OpenAPI-specs
- seeds the DB with fixtures data (supports PostgreSQL, MySQL, ClickHouse, Aerospike, Redis, Valkey, and optional MongoDB loading when used as a library)
- provides mocks for external services
- can be used as a library and ran together with unit-tests
- stores the results as an [Allure](http://allure.qatools.ru/) report with TMS integration support (TestIT, Allure TestOps)
- there is a [JSON-schema](#json-schema) to add autocomletion and validation for gonkey YAML files

To test changes against real storage services, run [`make test-integration`](integration).

## Table of contents

- [Gonkey: testing automation tool](#gonkey-testing-automation-tool)
  - [Table of contents](#table-of-contents)
  - [Using the CLI](#using-the-cli)
  - [Using gonkey as a library](#using-gonkey-as-a-library)
  - [Test scenario example](#test-scenario-example)
  - [Test status](#test-status)
  - [HTTP-request](#http-request)
  - [HTTP-response](#http-response)
  - [Variables](#variables)
    - [Assignment](#assignment)
      - [In the description of the test](#in-the-description-of-the-test)
      - [From a registered function](#from-a-registered-function)
      - [From the response of the previous test](#from-the-response-of-the-previous-test)
      - [From the response of currently running test](#from-the-response-of-currently-running-test)
      - [From a request caught by a mock](#from-a-request-caught-by-a-mock)
      - [From environment variables](#from-environment-variables)
      - [From cases](#from-cases)
  - [multipart/form-data requests](#multipartform-data-requests)
    - [Form](#form)
    - [File upload](#file-upload)
  - [Fixtures](#fixtures)
    - [Deleting data from tables](#deleting-data-from-tables)
    - [Record templates](#record-templates)
    - [Record inheritance](#record-inheritance)
    - [Record linking](#record-linking)
    - [Expressions](#expressions)
    - [PostgreSQL with pgx](#postgresql-with-pgx)
    - [ClickHouse](#clickhouse)
    - [Aerospike](#aerospike)
    - [Redis](#redis)
    - [MongoDB](#mongodb)
  - [Mocks](#mocks)
    - [Running mocks while using gonkey as a library](#running-mocks-while-using-gonkey-as-a-library)
    - [Mocks definition in the test file](#mocks-definition-in-the-test-file)
      - [Request constraints (requestConstraints)](#request-constraints-requestconstraints)
        - [nop](#nop)
        - [bodyMatchesJSON](#bodymatchesjson)
        - [bodyJSONFieldMatchesJSON](#bodyjsonfieldmatchesjson)
        - [pathMatches](#pathmatches)
        - [queryMatches](#querymatches)
        - [queryMatchesRegexp](#querymatchesregexp)
        - [methodIs](#methodis)
        - [headerIs](#headeris)
        - [bodyMatchesText](#bodymatchestext)
        - [bodyMatchesXML](#bodymatchesxml)
      - [Response strategies (strategy)](#response-strategies-strategy)
        - [nop](#nop-1)
        - [file](#file)
        - [constant](#constant)
        - [template](#template)
        - [uriVary](#urivary)
        - [methodVary](#methodvary)
        - [sequence](#sequence)
        - [basedOnRequest](#basedonrequest)
        - [dropRequest](#droprequest)
        - [delay](#delay)
        - [randomDelay](#randomdelay)
        - [chunkedDribbleDelay](#chunkeddribbledelay)
      - [Global mock delays (mockSettings)](#global-mock-delays-mocksettings)
      - [Calls count](#calls-count)
  - [Asynchronous assertions](#asynchronous-assertions)
  - [Retry policy](#retry-policy)
  - [Shell scripts usage](#shell-scripts-usage)
    - [Script definition](#script-definition)
    - [Running a script with parameterization](#running-a-script-with-parameterization)
  - [A DB query](#a-db-query)
    - [Test Format](#test-format)
    - [Query definition](#query-definition)
    - [Definition of DB request response](#definition-of-db-request-response)
    - [DB request parameterization](#db-request-parameterization)
    - [Ignoring ordering in DB response](#ignoring-ordering-in-db-response)
  - [JSON-schema](#json-schema)
    - [Setup in Jetbrains IDE](#setup-in-jetbrains-ide)
    - [Setup is VSCode IDE](#setup-is-vscode-ide)

## Using the CLI

To test a service located on a remote host, use gonkey as a console util.

The CLI is a separate module. Install it with `go install github.com/lamoda/gonkey/v2/cmd/gonkey@latest`.

`./gonkey -host <...> -tests <...> [-spec <...>] [-db_dsn <...> -fixtures <...>] [-allure] [-v]`

- `-spec <...>` path to a file or URL with the swagger-specs for the service
- `-host <...>` service host:port
- `-tests <...>` test file or directory
- `-db-type <...>` - database type. PostgreSQL, MySQL, ClickHouse, Aerospike, Redis, and Valkey are supported.
- `-aerospike_host <...>` when using Aerospike - connection URL in a form of `host:port/namespace`
- `-valkey_url <...>` when using Valkey, for example `valkey://localhost:6379`.
- `-redis_url <...>` when using Redis - connection address, for example `redis://user:password@localhost:6789/1?dial_timeout=1&db=1&read_timeout=6s&max_retries=2`
- `-db_dsn <...>` DSN for the test DB (the DB will be cleared before seeding!), supports PostgreSQL and ClickHouse
- `-fixtures <...>` fixtures directory
- `-allure` generate an Allure-report
- `-allure-format <...>` Allure report format: `v2`/`json` (modern JSON, default) or `v1`/`xml` (legacy XML)
- `-v` verbose output
- `-debug` debug output

You can't use mocks in this mode.

## Using gonkey as a library

To integrate functional and native Go tests and run them together, use gonkey as a library.

Create a test file, for example `func_test.go`.

Import gonkey as a dependency to your project in this file.

```go
import (
    "github.com/lamoda/gonkey/v2"
    "github.com/lamoda/gonkey/v2/mocks"
)
```

Create a test function.

```go
package test

import (
  "testing"

  _ "github.com/lib/pq" // PostgreSQL driver (required when using PostgreSQL)
  "github.com/lamoda/gonkey/v2"
  "github.com/lamoda/gonkey/v2/fixtures"
  "github.com/lamoda/gonkey/v2/mocks"
  "github.com/lamoda/gonkey/v2/models"
)

func TestFuncCases(t *testing.T) {
  // init the mocks if needed (details below)
  // m := mocks.NewNop(...)

  // init the DB to load the fixtures if needed (details below)
  // db := ...

  // For optional Aerospike support, create a storage/aerospike fixture loader
  // and register it with gonkey.WithStorage (details below).

  // create a server instance of your app
  srv := server.NewServer()
  defer srv.Close()

  // Optional: configure Allure via environment variables
  // os.Setenv("GONKEY_ALLURE_DIR", "./allure-results")      // directory for reports
  // os.Setenv("GONKEY_ALLURE_FORMAT", "v2")                 // format: v2 (JSON, default) or v1 (XML)

  // run test cases from your dir with Allure report generation
  gonkey.RunTests(t, srv.URL, "cases",
      gonkey.WithMocks(m),
      gonkey.WithSQL("main", db, fixtures.Postgres, "fixtures"),
      gonkey.WithDefaultStorage("main"),
      gonkey.WithAllureLabels(
          models.AllureLabel{Name: "package", Value: "api"},
          models.AllureLabel{Name: "testClass", Value: "UserHandler"},
      ),
  )
}
```

Starts from version 1.18.3, externally written fixture loader may be used for loading test data, if gonkey used as a library.
To start using the custom loader, you need to import the custom module, that contains implementation of fixtures.Loader interface.

Example with a redis fixtures loader:

```go
package test

import (
  "net/http"
  "net/http/httptest"
  "testing"

  redisLoader "github.com/lamoda/gonkey/v2/storage/redis"
  // redisLoader "custom_module/gonkey-redis" // custom implementation of a fixtures.Loader interface
  redisClient "github.com/redis/go-redis/v9"
  "github.com/lamoda/gonkey/v2"
)

func TestFuncCases(t *testing.T) {
  serveMux := http.NewServeMux()
  
  serveMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
    _, _ = w.Write([]byte("ok"))
  })
  
  srv := httptest.NewServer(serveMux)

  clientOptions, err := redisClient.ParseURL("redis://user:password@localhost:6789/1?dial_timeout=1&db=1&read_timeout=6s&max_retries=2")
  if err != nil {
    panic(err)
  }
  
  redisFixtureLoader := redisLoader.New(redisLoader.LoaderOptions{
    FixtureDir: "./fixtures",
    Redis:      clientOptions,
  })

  gonkey.RunTests(t, srv.URL, "./cases",
      gonkey.WithStorage("main", gonkey.Storage{Fixtures: redisFixtureLoader}),
      gonkey.WithDefaultStorage("main"),
  )
}
```

The tests can be now ran with `go test`, for example: `go test ./...`.

### Several storages in one run

```go
gonkey.RunTests(t, srv.URL, "cases",
    gonkey.WithSQL("main", postgresDB, fixtures.Postgres, "fixtures"),
    gonkey.WithSQL("billing", mysqlDB, fixtures.Mysql, "fixtures"),
    gonkey.WithDefaultStorage("main"),
)
```

Use `fixtures`, `dbQuery`/`dbResponse`, or `dbChecks` without a `dbName` for the
default storage. Entries in `fixturesWithDb` and `dbChecks` with a `dbName`
use the explicitly named storage. Both forms can appear in one scenario.
Fixture files for the same storage are loaded together, with `fixtures` first.
Use `gonkey.WithStorage` to register a custom loader, checker, or both. A
storage checker receives one routed DB check at a time. For a SQL checker
without a fixture loader, pass an empty fixture directory to `gonkey.WithSQL`.

The `runner` package entry points are deprecated and retain their existing behavior. Use `gonkey.RunTests` for new tests.

## Test scenario example

Request and expected response JSON can also be stored in separate files. Paths
are relative to the scenario YAML file. `overrideParams` replaces values in
the parsed JSON; use dotted object keys and bracket notation for array indexes.
`responseFromFile` represents the expected HTTP 200 response.

```yaml
- method: POST
  path: /orders
  requestFromFile:
    file: requests/create-order.json
    overrideParams:
      order[0].amount: 1000.01
  responseFromFile:
    file: responses/create-order.json
    overrideParams:
      order[0].amount: 1000.01
```

```yaml
- name: WHEN the list of orders is requested MUST successfully response
  method: GET
  status: ""
  path: /jsonrpc/v2/order.getBriefList
  query: ?id=550e8400-e29b-41d4-a716-446655440000&jsonrpc=2.0&user_id=00001

  fixtures:
    - order_0001
    - order_0002

  response:
    200: |
      {
        "id": "550e8400-e29b-41d4-a716-446655440000",
        "jsonrpc": "2.0",
        "result": {
          "data": [
            "ORDER0001",
            "ORDER0002"
          ],
          "meta": {
            "items": 0,
            "limit": 50,
            "page": 0,
            "pages": 0
          }
        }
      }

- name: WHEN one order is requested MUST response with user and sum
  method: POST
  path: /jsonrpc/v2/order.getOrder

  headers:
    Authorization: Bearer HsHG67d38hJKJFdfjj==
    Content-Type: application/json

  cookies:
    sid: ZmEwZDkwYzgwMmQzMGIzOGIxODM3ZmFiOTGJhMzU=
    lid: AAAEAFu/TdhHBg7UAgA=

  comparisonParams:
    ignoreValues: false
    ignoreArraysOrdering: false
    disallowExtraFields: false

  request: |
    {
      "jsonrpc": "2.0",
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "method": "order.getOrder",
      "params": [
        {
          "order_nr": {{ .orderNr }}
        }
      ]
    }

  response:
    200: |
      {
        "id": "550e8400-e29b-41d4-a716-446655440000",
        "jsonrpc": "2.0",
        "result": {
          "user_id": {{ .userId }},
          "amount": {{ .amount }},
          "token": "$matchRegexp(^\\w{16}$)"
        }
      }

  responseHeaders:
    200:
      Content-Type: "application/json"
      Cache-Control: "no-store, must-revalidate"
      Set-Cookie: "mycookie=123; Path=/; Domain=mydomain.com", "mycookie=456; Path=/; Domain=.mydomain.com"

  cases:
    - requestArgs:
        orderNr: ORDER0001
      responseArgs:
        200:
          userId: '0001'
          amount: 1000

    - requestArgs:
        orderNr: ORDER0002
      responseArgs:
        200:
          userId: '0001'
          amount: 72000
```

As you can see in this example, you can use Regexp for checking response body.
It can be used for all body (if it's plaint text):

```yaml
    response:
        200: "$matchRegexp(^xy+z$)"
```

or for elements of map/array (if it's JSON):

```yaml
    response:
        200: |
          {
            "id": "$matchRegexp([\\w-]+)",
            "jsonrpc": "$matchRegexp([12].0)",
            "result": [
              "data": [
                  "$matchRegexp(ORDER[0]{3}[0-9])",
                  "$matchRegexp(ORDER[0]{3}[0-9])"
              ],
            ]
          }
```

Also, "?" in query is optional

## Test status

`status` - a parameter, for specially mark tests, can have following values:

- `broken` - do not run test, only mark it as broken
- `skipped` - do not run test, skip it
- `focus` - run only this specific test, and mark all other tests with unset status as `skipped`

## Allure Metadata for TMS Integration

You can add Allure metadata to tests for integration with Test Management Systems (TestIT, Allure TestOps, etc.). Metadata is added in the `allure` section:

```yaml
- name: "Create user test"
  description: "Test verifies successful user creation with valid data"

  allure:
    links:                               # Links to TMS, issues, stories, etc.
      - name: "PROJECT-123"
        url: "https://testit.example.com/projects/PROJECT/tests/123"
        type: "tms"                      # TMS link for TestIT, Allure TestOps integration
      - name: "User Story"
        url: "https://jira.example.com/US-456"
        type: "issue"
    labels:                              # Labels for categorization
      - name: "severity"
        value: "critical"
      - name: "feature"
        value: "user-management"
      - name: "tag"
        value: "smoke"
      # TestIT integration labels (optional, can be set globally via WithAllureLabels)
      - name: "package"                  # e.g., "api", "cron", "consumer"
        value: "api"
      - name: "testClass"                # e.g., handler or method name
        value: "UserHandler"
    parameters:                          # Parameters for display
      - name: "environment"
        value: "staging"

  method: POST
  path: /api/users
  ...
```

By default, gonkey generates reports in modern Allure 2 format (JSON). To use legacy XML format (Allure 1.x), specify `-allure-format=v1` or `GONKEY_ALLURE_FORMAT=v1`.

### Global TestIT Labels (WithAllureLabels)

When using gonkey as a library, you can set default `package` and `testClass` labels globally via `WithAllureLabels`:

```go
gonkey.RunTests(t, srv.URL, "cases",
    gonkey.WithAllureLabels(
        models.AllureLabel{Name: "package", Value: "api"},
        models.AllureLabel{Name: "testClass", Value: "UserHandler"},
    ),
)
```

These labels are used for TestIT integration and help organize tests by component (`package`) and implementation class (`testClass`). Typical values:
- `package`: "api", "cron", "consumer", "scheduler"
- `testClass`: handler or method name, e.g., "OrdersHandler", "CreateUser"

**Priority**: Test-level labels (defined in YAML) always override these global defaults. This allows you to:
1. Set common labels once in your test setup
2. Override them for specific tests when needed

## HTTP-request

`method` - a parameter for HTTP request type, the format is in the example above.

`path` - a parameter for URL path, the format is in the example above.

`headers` - a parameter for HTTP headers, the format is in the example above.

`cookies` - a parameter for cookies, the format is in the example above.

## HTTP-response

`response` - the HTTP response body for the specified HTTP status codes.

`responseHeaders` - all HTTP response headers for the specified HTTP status codes.

## Variables

You can use variables in the description of the test, the following fields are supported:

- method
- description
- path
- query
- headers
- request
- response
- responseHeaders values
- dbQuery
- dbResponse
- mocks body
- mocks headers
- mocks requestConstraints
- form

Example:

```yaml
- method: "{{ $method }}"
  description: "{{ $description }}"
  path: "/some/path/{{ $pathPart }}"
  query: "{{ $query }}"
  headers:
    header1: "{{ $header }}"
  request: '{"reqParam": "{{ $reqParam }}"}'
  response:
    200: "{{ $resp }}"
  responseHeaders:
    200:
      Foo: "{{ $header }}"
  mocks:
    server_mock:
      strategy: constant
      body: >
        {
          "message": "{{ $mockParam }}"
        }
      statusCode: 200
  dbQuery: >
    SELECT id, name FROM testing_tools WHERE id={{ $sqlQueryParam }}
  dbResponse:
    - '{"id": {{ $sqlResultParam }}, "name": "gonkey"}'
```

You can assign values to variables in the following ways (priorities are from top to bottom):

- in the description of the test
- from the response of the previous test
- from the response of currently running test
- from a request caught by a mock of the previous test
- from environment variables

### Assignment

#### In the description of the test

Example:

```yaml
- method: "{{ $method }}"
  path: "/some/path/{{ $pathPart }}"
  variables:
    reqParam: "reqParam_value"
    method: "POST"
    pathPart: "part_of_path"
    query: "query_val"
    header: "header_val"
    resp: "resp_val"
  query: "{{ $query }}"
  headers:
    header1: "{{ $header }}"
  request: '{"reqParam": "{{ $reqParam }}"}'
  response:
    200: "{{ $resp }}"
```

#### From a registered function

When using Gonkey as a Go library, register functions by name through `gonkey.WithVariableFunctions`. Each function has the signature `func() (string, error)`. This example uses `uuid` from the Go standard library.

```go
gonkey.RunTests(t, srv.URL, "cases",
    gonkey.WithVariableFunctions(map[string]gonkey.VariableFunction{
        "generateUUID4": func() (string, error) {
            return uuid.NewV4().String(), nil
        },
    }),
)
```

Set a variable's entire value to `$name()` to call a registered function. Gonkey evaluates the variable once per test or case and reuses its value in the request and checks. If the function returns an error, the test fails before sending the request.

```yaml
- name: Echo a generated UUID
  method: POST
  path: /echo
  variables:
    myUUID: $generateUUID4()
  request: "{{$myUUID}}"
  response:
    200: "{{$myUUID}}"
```

#### From the response of the previous test

Example:

```yaml
# if the response is plain text
- name: "get_last_post_id"
  ...
  variables_to_set:
          200: "id"

# if the response is JSON
- name: "get_last_post_info"
  variables_to_set:
          200:
            id: "id"
            title: "title"
            authorId: "author_info.id"
```

You can access nested fields like this:
> "author_info.id"

Any nesting levels are supported.

#### From the response of currently running test

Example:

```yaml
- name: Get info with database
  method: GET
  path: "/info/1"
  variables_to_set:
    200:
      golang_id: query_result.0.0
  response:
    200: '{"result_id": "1", "query_result": [[ {{ $golang_id }} , "golang"], [2, "gonkey"]]}'
  dbQuery: >
    SELECT id, name FROM testing_tools WHERE id={{ $golang_id }}
  dbResponse:
    - '{"id": {{ $golang_id}}, "name": "golang"}'
```

#### From a request caught by a mock

A mock can capture values of the request it receives into variables. Variables become available *after* the test finishes, so they can be used in subsequent tests.

Use `variablesToSet` on the mock definition (at the same level as `strategy`). The values are templates that read the incoming request using the same syntax as the [template reply strategy](#template): `{{ .request.Json }}`, `{{ .request.Query "name" }}` and `{{ .request.Header "name" }}`.

Short form:

```yaml
- name: "create user"
  ...
  mocks:
    backend:
      strategy: constant
      body: '{"ok": true}'
      variablesToSet:
        capturedUserId: '{{ .request.Json.user.id }}'
        capturedPage:   '{{ .request.Query "page" }}'
        capturedToken:  '{{ .request.Header "X-Auth-Token" }}'

- name: "next test can use captured values"
  ...
  request: '{"user_id": "{{ $capturedUserId }}"}'
```

If the mock (more precisely, the definition holding `variablesToSet`) is called several times within one test, the value of the last call is stored by default. Use the full form with `fromCall` to keep the value of the first call instead:

```yaml
      variablesToSet:
        capturedUserId:
          template: '{{ .request.Json.user.id }}'
          fromCall: first    # first | last (default)
```

Notes:

- unlike the response-based `variables_to_set`, the values are template strings, not field paths, and the map is flat (a request has no status code);
- `variablesToSet` can be attached to nested definitions of composite strategies (`uriVary`, `methodVary`, `sequence`, `basedOnRequest`) — e.g. in `sequence` each element captures its own call, which lets you capture a specific call by number;
- variables are captured only from requests that passed `requestConstraints`; a missing JSON field is reported as a test error;
- give each captured variable a unique name — if two mock definitions capture into the same name, which value wins is not guaranteed and the test may become flaky;
- with truly concurrent calls to the same definition "first/last" means the order in which the mock processed the requests;
- if the same name is also assigned via the response-based `variables_to_set` of the same test, the response value wins.

#### From environment variables

Gonkey automatically checks if variable exists in the environment variables (case-sensitive) and loads a value from there, if it exists.

The Go library does not load env-files. If your tests need values from one, load it in your test setup before calling Gonkey. For example, with `godotenv`:

```go
func TestMain(m *testing.M) {
    if err := godotenv.Load(".env.test"); err != nil {
        log.Fatal(err)
    }
    os.Exit(m.Run())
}
```

`godotenv.Load` keeps environment variables that are already set. The `gonkey` command-line tool also supports `-env-file`.

Example of an env file:

```.env
jwt=some_jwt_value
secret=my_secret
password=private_password
```

An env-file can be convenient for local test values such as passwords and keys.

#### From cases

You can describe variables in *cases* section of a test.

Example:

```yaml
- name: Get user info
  method: GET
  path: "/user/1"
  response:
    200: '{ "user_id": "1", "name": "{{ $name }}", "surname": "{{ $surname }}" }'
  cases:
    - variables:
        name: John
        surname: Doe
```

Variables like these will be available through another cases if not redefined.

## multipart/form-data requests
You must specify the type of request:
- POST

Header (optional):
> Content-Type: multipart/form-data

with _boundary_ (optional):
> Content-Type: multipart/form-data; boundary=--some-boundary


### Form
Example:

```yaml
 - name: "upload-form"
   method: POST
   form:
     fields:
       field_name1: "field_name1 value"
       name2: "name2 value"
       "custom_struct_field[0]": "custom_struct_field 0"
       "custom_struct_field[1]": "custom_struct_field 1"
       "custom_struct_field[inner_obj][field]": "inner_obj field value"
   headers:
     Content-Type: multipart/form-data # case-sensitive, can be omitted
   response:
     200: |
       {
         "status": "OK"
       }
```

### File upload
You can upload files in test request.
Example:

Example:

```yaml
 - name: "upload-files"
   method: POST
   form:
       files:
         file1: "testdata/upload-files/file1.txt"
         file2: "testdata/upload-files/file2.log"
   headers:
     Content-Type: multipart/form-data
   response:
     200: |
       {
         "status": "OK"
       }
```

with form:
```yaml
 - name: "upload-multipart-form-data"
   method: POST
   form:
     fields:
       field_name1: "field_name1 value"
     files:
       file1: "testdata/upload-files/file1.txt"
       file2: "testdata/upload-files/file2.log"
   headers:
     Content-Type: multipart/form-data # case-sensitive, can be omitted
   response:
     200: |
       {
         "status": "OK"
       }
```

## Fixtures

### Fixture Engine for PostgreSQL

With either `database/sql` or pgx, declare a variable once and reuse it in fixture fields, HTTP and checks. Here PostgreSQL generates a numeric `customers.id`. Associate [fixture.schema.json](fixture.schema.json) with fixture YAML in your editor.

```yaml
# test.yaml
- name: Customer orders
  method: GET
  variables:
    token: $uuid()
    customerName: John
    active: true
  fixtures: [customer, orders]
  path: /customers/{{$customerId}}
  response:
    200: '{"id": {{$customerId}}, "token": "{{$token}}"}'
  dbChecks:
    - dbQuery: SELECT customer_id FROM orders WHERE customer_id = {{$customerId}}
      dbResponse:
        - '{"customer_id": {{$customerId}}}'
```

```yaml
# fixtures/customer.yaml
tables:
  customers:
    - $name: customer
      token: "{{$token}}"
      name: "{{$customerName}}"
      active: "{{$active}}"
exports:
  customerId: $customer.id
```

```yaml
# fixtures/orders.yaml
inherits: [customer]
tables:
  orders:
    - customer_id: "{{$customerId}}"
      description: "Order for {{$customerName}}"
```

- A whole placeholder preserves the YAML scalar type, including null. Quote numeric strings in `variables`. Mixed strings interpolate as text. Nested JSON objects and lists are traversed. Use PostgreSQL array literals for native arrays.
- The built-in `$uuid()` runs once per variable per test or case. Registered functions take precedence. A generator written directly in a fixture runs per field.
- Dependencies load first, once per load. Cycles fail. Tables are cleared together before insertion. A reference like `$customer.id` reads a previously inserted batch in this load. Named records stay private. `RETURNING` can supply any stored column, including generated keys with other names.
- Each file publishes explicit `exports` to later files. After commit the runner applies them to this test only. Existing names cannot be overwritten. Legacy declarations and response/mock captures can still feed subsequent requests in the same file. Independent files start with the configured variables.
- Fixture inserts bind data parameters. Only explicit `$eval(...)` in a column runs SQL. Keep SQL expressions static. Legacy `dbQuery` is a text template, so only interpolate trusted values there.
- `fixtures.Loader.Load` remains valid. Loaders may implement `LoadWithVariables([]string, *variables.Variables) error`. Other built-in storage loaders retain their previous syntax. The storage registry still groups files by storage.

Typical preparation errors follow.

```text
fixture customer.yaml: table customers: record 1, field token: variable "token" is not defined
fixture customer.yaml: cannot export "customerId": variable already exists in test context
fixture customer.yaml: cannot export "customerId": field "id" is not available in record "customer"
```

To seed the DB before the test, gonkey uses fixture files.

- You can use schema in PostreSQL: schema.table_name

File example:

```yaml
# fixtures/comments.yml
inherits:
  - another_fixture
  - yet_another_fixture

tables:
  posts:
    - $name: janes_post
      title: New post
      text: Post text
      author: Jane Dow
      created_at: 2016-01-01 12:30:12
      updated_at: 2016-01-01 12:30:12

    - $name: apples_post
      title: Morning digest
      text: Text
      author: Apple Seed
      created_at: 2016-01-01 12:30:12
      updated_at: 2016-01-01 12:30:12

  comments:
    - post_id: $janes_post.id
      content: A comment...
      author_name: John Doe
      author_email: john@doe.com
      created_at: 2016-01-01 12:30:12
      updated_at: 2016-01-01 12:30:12

    - post_id: $apples_post.id
      content: Another comment...
      author_name: John Doe
      author_email: john@doe.com
      created_at: 2016-01-01 12:30:12
      updated_at: 2016-01-01 12:30:12

  another_table:
      ...
  ...
```

Records in fixtures can use templates, inherit and reference each other.

### Deleting data from tables

To clear the table before the test put square brackets next to the table name.

Example:

```yaml
# fixtures/empty_posts_table.yml
tables:
  posts: []
```

### Record templates

Usually, to insert a record to a DB, it's necessary to list all the fields without default values. Oftentimes, many of those fields are not important for the test, and their values repeat from one fixture to another, creating unnecessary visual garbage and making the maintenance harder.

With templates you can inherit the fields from template record redefining only the fields that are important for the test.

Template definition example:

```yaml
templates:
  dummy_client:
    name: Dummy Client Name
    age: 35
    ip: 127.0.0.1
    is_deleted: false

  dummy_deleted_client:
    $extend: dummy_client
    is_deleted: true

tables:
  ...
```

Example of using a template in a fixture:

```yaml
templates:
   ...
tables:
   clients:
      - $extend: dummy_client
      - $extend: dummy_client
        name: Josh
      - $extend: dummy_deleted_client
        name: Jane
```

As you might have noticed, templates can be inherited as well with `$extend` keyword, but only if by the time of the dependent template definition the parent template is already defined (in this file or any other referenced with `inherits`).

### Record inheritance

Records can be inherited as well using `$extend`.

To inherit a record, first you need to assign this record a name using `$name`:

```yaml
# fixtures/post.yaml
tables:
  posts:
    - $name: regular_post
      title: Post title
      text: Some text
```

Names assigned to records must be unique among all loaded fixture files, as well as they must not interfere with template names.

In another fixture file you need to declare that a certain record inherits an earlier defined record with `$extend`, just like with the templates:

```yaml
# fixtures/deleted_post.yaml
inherits:
  - post
tables:
  posts:
    - $extend: regular_post
      is_deleted: true
```

Don't forget to declare the dependency between files in `inherits`, to make sure that one file is always loaded together with the other one.

It's important to note that record inheritance only works with different fixture files. It's not possible to declare inheritance within one file.

### Record linking

Despite the fact that fixture files allow you to set values for autoincrement columns (usually `id`), it's not recommended doing it. It's very difficult to control that all the values for `id` are correct between different files and that they never interfere. In order to let the DB assign autoincrement values its enough to not set the value explicitly.

However, if the value for `id` is not set explicitly, how is it possible to link several entities that should reference each other with ids? Fixtures let us to reference previously inserted records by their name, using `$refName.fieldName`.

Let's declare a named record:

```yaml
# fixtures/post.yaml
tables:
  posts:
    - $name: regular_post
      title: Post title
      text: Some text
```

Now, in order to link `posts` and `comments` tables, we can address the record using its name (`$regular_post`) and pass the field where the value should be taken from (`id`):

```yaml
# fixtures/comment.yaml
tables:
  comments:
    - post_id: $regular_post.id
      content: A comment...
      author_name: John Doe
```

You can only reference fields of a previously inserted record. It's impossible to reference template fields, when trying to do that you'll get an `undefined reference` error.

Take a note of a limitation: you can't reference records within one table of one file.

### Expressions

When you need to write an expression execution result to the DB and not a static value, you can use `$eval()` construct. Everything inside the brackets will be inserted into the DB as raw, non-escaped data. This way, within `$eval()` you can write everything you would in a regular query.

For instance, this construct allows the insertion of current date and time as a field value:

```yaml
tables:
  comments:
    - created_at: $eval(NOW())
```

### PostgreSQL with pgx

For library use, install the optional module with `go get github.com/lamoda/gonkey/v2/storage/pgx`. The fixture loader and checker accept a `*pgxpool.Pool` or a `*pgx.Conn`.

```go
import (
    "github.com/jackc/pgx/v5/pgxpool"

    "github.com/lamoda/gonkey/v2"
    pgxStorage "github.com/lamoda/gonkey/v2/storage/pgx"
)

ctx := t.Context()
pool, err := pgxpool.New(ctx, dsn)
if err != nil {
    t.Fatal(err)
}
defer pool.Close()

gonkey.RunTests(t, server.URL, "./cases",
    gonkey.WithStorage("main", gonkey.Storage{
        Fixtures: pgxStorage.NewLoader(ctx, pool, "./fixtures", false),
        Checker:  pgxStorage.NewChecker(ctx, pool),
    }),
    gonkey.WithDefaultStorage("main"),
)
```

Use the same PostgreSQL fixture files and SQL checks (`dbQuery`, `dbResponse`, and `dbChecks`). By default the loader clears fixture tables with `TRUNCATE ... CASCADE` before inserting data, so use a test database. See the [pgx integration test](integration#postgresql-with-pgx).

### ClickHouse

In the CLI, use `-db-type clickhouse -db_dsn 'clickhouse://user:password@localhost:9000/test'`.
The optional `github.com/lamoda/gonkey/v2/storage/clickhouse` module works with a connection from
[clickhouse-go/v2](https://github.com/ClickHouse/clickhouse-go) over the native or HTTP protocol.

```go
gonkey.RunTests(t, server.URL, "cases",
    gonkey.WithStorage("clickhouse", gonkey.Storage{
        Fixtures: clickhouseStorage.NewLoader(t.Context(), conn, "fixtures", false),
        Checker:  clickhouseStorage.NewChecker(t.Context(), conn),
    }),
    gonkey.WithDefaultStorage("clickhouse"),
)
```

Import the module as `clickhouseStorage` and pass the connection returned by `clickhouse.Open`.
YAML fixtures use `tables` and optional `inherits`. Table names can include the database
(`test.events`). The loader truncates listed tables before inserting rows, so use a test
database. An empty row list clears the table and omitted fields use ClickHouse defaults.

Use `dbQuery` with `dbResponse`, or list checks under `dbChecks`. Each result row is a
JSON object whose keys are the selected column names or aliases. Use `ORDER BY` when
the expected response depends on row order. See the [integration scenario](integration/cases/clickhouse/users.yaml).

### Aerospike

Aerospike fixture support is provided by the optional module `github.com/lamoda/gonkey/v2/storage/aerospike`. Add it to your project with `go get github.com/lamoda/gonkey/v2/storage/aerospike`. For library use, pass `aerospike.NewLoader(aerospike.New(client, namespace), fixturesDir, debug)` as the `Fixtures` field of `gonkey.Storage`.

```go
import (
    aerospikeClient "github.com/aerospike/aerospike-client-go/v5"
    aerospikeStorage "github.com/lamoda/gonkey/v2/storage/aerospike"
)

client, err := aerospikeClient.NewClient("localhost", 3000)
if err != nil {
    panic(err)
}
loader := aerospikeStorage.NewLoader(aerospikeStorage.New(client, "test"), "./fixtures", false)
gonkey.RunTests(t, srv.URL, "./cases",
    gonkey.WithStorage("main", gonkey.Storage{Fixtures: loader}),
    gonkey.WithDefaultStorage("main"),
)
```

To check records, pass `aerospikeStorage.NewChecker(aerospikeStorage.New(client, "test"))` as the `Checker` field of the same `gonkey.Storage`. Set `dbQuery` to JSON containing the set and key:

```yaml
dbQuery: '{"set":"users","key":"user-1"}'
dbResponse:
  - '{"name":"Alice","active":true}'
```

Fixtures files format is a bit different, yet the same basic principles applies:

```yaml
sets:
  set1:
    key1:
      bin1: "value1"
      bin2: 1
    key2:
      bin1: "value2"
      bin2: 2
      bin3: 2.569947773654566473
  set2:
    key1:
      bin4: false
      bin5: null
      bin1: '"'
    key2:
      bin1: "'"
      bin5:
        - 1
        - '2'
```

Fixtures templates are also supported:

```yaml
templates:
  base_tmpl:
    bin1: value1
  extended_tmpl:
    $extend: base_tmpl
    bin2: value2

sets:
  set1:
    key1:
      $extend: base_tmpl
      bin1: overwritten
  set2:
    key1:
      $extend: extended_tmpl
      bin2: overwritten
```

Records linking and expressions are currently not supported.

### Redis

Redis and Valkey use the same fixture format. For Redis, use the optional module
`github.com/lamoda/gonkey/v2/storage/redis` with `redis.Options` from `go-redis`.
For Valkey, use `github.com/lamoda/gonkey/v2/storage/valkey` with
`LoaderOptions.Valkey` set to a `valkey.ClientOption` from `valkey-go`.
Pass either loader as `FixtureLoader` when using Gonkey as a library.

List of supported data structures:

- Plain key/value
- Set
- Hash
- List
- ZSet (sorted set)

Fixture file example:

```yaml
inherits:
  - template1
  - template2
  - other_fixture
templates:
  keys:
    - $name: parentKeyTemplate
      values:
        baseKey:
          expiration: 1s
          value: 1
    - $name: childKeyTemplate
      $extend: parentKeyTemplate
      values:
        otherKey:
          value: 2
  sets:
    - $name: parentSetTemplate
      expiration: 10s
      values:
        - value: a
    - $name: childSetTemplate
      $extend: parentSetTemplate
      values:
        - value: b
  hashes:
    - $name: parentHashTemplate
      values:
        - key: a
          value: 1
        - key: b
          value: 2
    - $name: childHashTemplate
      $extend: parentHashTemplate
      values:
        - key: c
          value: 3
        - key: d
          value: 4
  lists:
    - $name: parentListTemplate
      values:
        - value: 1
        - value: 2
    - $name: childListTemplate
      values:
        - value: 3
        - value: 4
  zsets:
    - $name: parentZSetTemplate
      values:
        - value: 1
          score: 2.1
        - value: 2
          score: 4.3
    - $name: childZSetTemplate
      value:
        - value: 3
          score: 6.5
        - value: 4
          score: 8.7
databases:
  1:
    keys:
      $extend: childKeyTemplate
      values:
        key1:
          value: value1
        key2:
          expiration: 10s
          value: value2
    sets:
      values:
        set1:
          $extend: childSetTemplate
          expiration: 10s
          values:
            - value: a
            - value: b
        set3:
          expiration: 5s
          values:
            - value: x
            - value: y
    hashes:
      values:
        map1:
          $extend: childHashTemplate
          values:
            - key: a
              value: 1
            - key: b
              value: 2
        map2:
          values:
            - key: c
              value: 3
            - key: d
              value: 4
    lists:
      values:
        list1:
          $extend: childListTemplate
          values:
            - value: 1
            - value: 100
            - value: 200
    zsets:
      values:
        zset1:
          $extend: childZSetTemplate
          values:
            - value: 5
              score: 10.1
  2:
    keys:
      values:
        key3:
          value: value3
        key4:
          expiration: 5s
          value: value4
```

### MongoDB

MongoDB fixture support is provided by the optional module `github.com/lamoda/gonkey/v2/storage/mongo`. Add it with `go get github.com/lamoda/gonkey/v2/storage/mongo`, create a MongoDB v2 client, then pass the loader through `FixtureLoader`:

```go
import (
	"context"

	mongoStorage "github.com/lamoda/gonkey/v2/storage/mongo"
	"github.com/lamoda/gonkey/v2"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

client, err := mongo.Connect(options.Client().ApplyURI("mongodb://localhost:27017"))
if err != nil {
	panic(err)
}
defer client.Disconnect(context.Background())

loader := mongoStorage.NewLoader(mongoStorage.New(client), "./fixtures", false)
gonkey.RunTests(t, srv.URL, "./cases",
    gonkey.WithStorage("main", gonkey.Storage{Fixtures: loader}),
    gonkey.WithDefaultStorage("main"),
)
```

To check documents, pass `mongoStorage.NewChecker(mongoStorage.New(client))` as the `Checker` field of the same `gonkey.Storage`. `dbQuery` is Extended JSON with the database, collection, and optional filter:

```yaml
dbQuery: '{"database":"app","collection":"users","filter":{"active":true}}'
dbResponse:
  - '{"name":"Alice","active":true}'
```

Fixture files support database-qualified collection names, templates, inheritance, and references:

```yaml
collections:
  app.users:
    - $name: user
      _id: 1
      name: Alice
  app.orders:
    - user_id: $user._id
      total: 42
```

An unqualified collection name uses the `public` database for compatibility with the previous Mongo fixture loader.

## Mocks

In order to imitate responses from external services, use mocks.

A mock is a web server that is running on-the-fly, and is populated with certain logic before the execution of each test. The logic defines what the server responses to a certain request. It's defined in the test file.

### Running mocks while using gonkey as a library

Before running tests, all planned mocks are started. It means that gonkey spins up the given number of servers and each one of them gets a random port assigned.

```go
// create empty server mocks
m := mocks.NewNop(
    "cart",
    "loyalty",
    "catalog",
    "madmin",
    "okz",
    "discounts",
)

// spin up mocks
err := m.Start()
if err != nil {
    t.Fatal(err)
}
defer m.Shutdown()
```

After spinning up the mock web-servers, we can get their addresses (host and port). Using those addresses, you can configure your service to send their requests to mocked servers instead of real ones.

```go
// configuring and running the service
srv := server.NewServer(&server.Config{
 CartAddr:      m.Service("cart").ServerAddr(),
 LoyaltyAddr:   m.Service("loyalty").ServerAddr(),
 CatalogAddr:   m.Service("catalog").ServerAddr(),
 MadminAddr:    m.Service("madmin").ServerAddr(),
 OkzAddr:       m.Service("okz").ServerAddr(),
 DiscountsAddr: m.Service("discounts").ServerAddr(),
})
defer srv.Close()
```

As soon as you spinned up your mocks and configured your service, you can run the tests.

```go
gonkey.RunTests(t, srv.URL, "tests/cases",
    gonkey.WithMocks(m),
)
```

Additionally, the library registers special environment variables `GONKEY_MOCK_<MOCK_NAME>`, which contain the address and port of the corresponding mock server. You can use these environment variables when writing tests.

### Mocks definition in the test file

Each test communicates a configuration to the mock-server before running. This configuration defines the responses for specific requests in the mock-server. The configuration is defined in a YAML-file with test in the `mocks` section.

The test file can contain any number of mock service definitions:

```yaml
- name: Test with mocks
  ...
  mocks:
    service1:
      ...
    service2:
      ...
    service3:
      ...
  request:
    ...
```

Each mock-service definition consists of:

`requestConstraints` - an array of constraints that are applied on a received request. If at least one constraint is not satisfied, the test is considered failed. The list of all possible checks is provided below.

`strategy` - the strategy of mock responses. The list of all possible strategies is provided below.

The rest of the keys on the first nesting level are parameters to the strategy. Their variety is different for each strategy.

A configuration example for one mock-service:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - ...
        - ...
      strategy: strategyName
      strategyParam1: ...
      strategyParam2: ...
    ...
```

#### Request constraints (requestConstraints)

The request to the mock-service can be validated using one or more constraints defined below.

The definition of each constraint contains of the `kind` parameter that indicates which constraint will be applied.

All other keys on this level are constraint parameters. Each constraint has its own parameter set.

##### nop

Empty constraint. Always successful.

No parameters.

Example:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - kind: nop
    ...
```

##### bodyMatchesJSON

Checks that the request body is JSON, and it corresponds to the JSON defined in the `body` parameter.

Parameters:

- `body` (mandatory) - expected JSON. All keys on all levels defined in this parameter must be present in the request body.

Example:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        # this check will demand that the request contains keys key1, key2 and subKey1
        # and their values set to value1 and value2. However, it's fine if the request has
        # other keys not mentioned here.
        - kind: bodyMatchesJSON
          body: >
            {
              "key1": "value1",
              "key2": {
                "subKey1": "value2",
              }
            }
    ...
```

##### bodyJSONFieldMatchesJSON

When request body is JSON, checks that value of particular JSON-field is string-packed JSON
that matches to JSON defined in `value` parameter.

Parameters:

- `path` (mandatory) - path to string field, containing JSON to check.
- `value` (mandatory) - expected JSON.

Example:

Origin request that contains string-packed JSON

```yaml
  {
      "field1": {
        "field2": "{\"stringpacked\": \"json\"}"
      }
  }
```

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - kind: bodyJSONFieldMatchesJSON
          path: field1.field2
          value: |
            {
              "stringpacked": "json"
            }
  ...
```

##### pathMatches

Checks that the request path corresponds to the expected one.

Parameters:

- `path` - a string with the expected request path value;
- `regexp` - a regular expression to check the path value against.

Example:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - kind: pathMatches
          path: /api/v1/test/somevalue
    service2:
      requestConstraints:
        - kind: pathMatches
          regexp: ^/api/v1/test/.*$
    ...
```

##### queryMatches

Checks that the GET request parameters correspond to the ones defined in the `query` parameter.

Parameters:

- `expectedQuery` (mandatory) - a list of parameters to compare the parameter string to. The order of parameters is not important.

Examples:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        # this check will demand that the request contains key1 и key2
        # and the values are key1=value1, key1=value11 и key2=value2.
        # Keys not mentioned here are omitted while running the check.
        - kind: queryMatches
          expectedQuery:  key1=value1&key2=value2&key1=value11
    ...
```

##### queryMatchesRegexp

Expands `queryMatches` so it can be used with regexp pattern matching.

Parameters:

- `expectedQuery` (mandatory) - a list of parameters to compare the parameter string to. The order of parameters is not important.

Example:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        # works similarly to queryMatches with an addition of $matchRegexp usage
        - kind: queryMatchesRegexp
          expectedQuery:  key1=value1&key2=$matchRegexp(\\d+)&key1=value11
    ...
```

##### methodIs

Checks that the request method corresponds to the expected one.

Parameters:

- `method` (mandatory) - string to compare the request method to.

There are also 2 short variations that don't require `method` parameter:

- `methodIsGET`
- `methodIsPOST`

Example:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - kind: methodIs
          method: PUT
    service2:
      requestConstraints:
        - kind: methodIsPOST
    ...
```

##### headerIs

Checks that the request has the defined header and (optional) that its value either equals the pre-defined one or falls under the definition of a regular expression.

Parameters:

- `header` (mandatory) - name of the header that is expected with the request;
- `value` - a string with the expected request header value;
- `regexp` - a regular expression to check the header value against.

Examples:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - kind: headerIs
          header: Content-Type
          value: application/json
    service2:
      requestConstraints:
        - kind: headerIs
          header: Content-Type
          regexp: ^(application/json|text/plain)$
    ...
```

##### bodyMatchesText

Checks that the request has the defined body text, or it falls under the definition of a regular expression.

Parameters:

- `body` - a string with the expected request body value;
- `regexp` - a regular expression to check the body value against.

Examples:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - kind: bodyMatchesText
            body: |-
              query HeroNameAndFriends {
                    hero {
                      name
                      friends {
                        name
                      }
                    }
                  }
    service2:
      requestConstraints:
        - kind: bodyMatchesText
            regexp: (HeroNameAndFriends)
    ...
```

##### bodyMatchesXML

Checks that the request body is XML, and it matches to the XML defined in the `body` parameter.

Parameters:

- `body` (mandatory) - expected XML.

Example:

```yaml
  ...
  mocks:
    service1:
      requestConstraints:
        - kind: bodyMatchesXML
          body: |
            <Person>
              <Company>Hogwarts School of Witchcraft and Wizardry</Company>
              <FullName>Harry Potter</FullName>
              <Email where="work">hpotter@hog.gb</Email>
              <Email where="home">hpotter@gmail.com</Email>
              <Addr>4 Privet Drive</Addr>
              <Group>
                <Value>Hexes</Value>
                <Value>Jinxes</Value>
              </Group>
            </Person>
  ...
```

#### Response strategies (strategy)

Response strategies define what mock will response to incoming requests.

##### nop

Empty strategy. All requests are served with `204 No Content` and empty body.

No parameters.

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: nop
    ...
```

##### file

Returns a response read from a file.

Parameters:

- `filename` (mandatory) - name of the file that contains the response body;
- `statusCode` - HTTP-code of the response, the default value is `200`;
- `overrideParams` - map of JSON paths to replacement values. Use dots for object keys and brackets for array indexes, as in `order[0].amount`. Array indexes start at zero and must already exist. Replacements apply to the response body in lexicographic path order;
- `headers` - response headers.

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: file
      filename: responses/service1_success.json
      statusCode: 500
      overrideParams:
        order[0].amount: 1000.01
      headers:
        Content-Type: application/json
    ...
```

##### constant

Returns a defined response.

Parameters:

- `body` sets the response body. If only `statusCode` is given, the body is empty.
- `statusCode` - HTTP-code of the response, the default value is `200`;
- `headers` - response headers.

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: constant
      body: >
        {
          "status": "error",
          "errorCode": -32884,
          "errorMessage": "Internal error"
        }
      statusCode: 500
    ...
```

##### template

This strategy gives ability to use incoming request data into mock response.
Implemented with package [text/template](https://pkg.go.dev/text/template).
Automatically preload incoming request into variable named `request`.

Parameters:

- `body` (mandatory) - sets the response body, must be valid `text/template` string;
- `statusCode` - HTTP-code of the response, the default value is `200`;
- `headers` - response headers.

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: template
      body: >
        {
          "value-from-query": {{ .request.Query "value" }},
          "value-from-header": "{{ .request.Header "X-Some-Header" }}",
          "data-from-body": {{ .request.Json.data }}
        }
      statusCode: 200
    ...
```

##### uriVary

Uses different response strategies, depending on a path of a requested resource.

When receiving a request for a resource that is not defined in the parameters, the test will be considered failed.

Parameters:

- `uris` (mandatory) - a list of resources, each resource can be configured as a separate mock-service using any available request constraints and response strategies (see example)
- `basePath` - common base route for all resources, empty by default

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: uriVary
      basePath: /v2
      uris:
        /shelf/books:
          strategy: file
          filename: responses/books_list.json
          statusCode: 200
        /shelf/books/1:
          strategy: constant
          body: >
            {
              "error": "book not found"
            }
          statusCode: 404
    ...
```

##### methodVary

Uses various response strategies, depending on the request method.

When receiving a request with a method not defined in methodVary, the test will be considered failed.

Parameters:

- `methods` (mandatory) - a list of methods, each method can be configured as a separate mock-service using any available request constraints and response strategies (see example)

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: methodVary
      methods:
        GET:
          # nothing stops us from using `uriVary` strategy here
          # this way we can form different responses to different
          # method+resource combinations
          strategy: constant
          body: >
            {
              "error": "book not found"
            }
          statusCode: 404
        POST:
          strategy: nop
          statusCode: 204
    ...
```

##### sequence

With this strategy for each consequent request you will get a reply defined by a consequent nested strategy.

If no nested strategy specified for a request, i.e. arrived more requests than nested strategies specified, the test will be considered failed.

Parameters:

- `sequence` (mandatory) - list of nested strategies.

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: sequence
      sequence:
        # Responds with a different text on each consequent request:
        # "1" for first call, "2" for second call and so on.
        # For 5th and later calls response will be 404 Not Found.
        - strategy: constant
          body: '1'
        - strategy: constant
          body: '2'
        - strategy: constant
          body: '3'
        - strategy: constant
          body: '4'
    ...
```

##### basedOnRequest

Allows multiple requests with same request path. Concurrent safe.

When receiving a request for a resource that is not defined in the parameters, the test will be considered failed.

Parameters:

- `uris` (mandatory) - a list of resources, each resource can be configured as a separate mock-service using any available request constraints and response strategies (see example)

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: basedOnRequest
      uris:
        - strategy: constant
          body: >
            {
              "ok": true
            }
          requestConstraints:
            - kind: queryMatches
              expectedQuery: "key=value1"
            - kind: pathMatches
              path: /request
        - strategy: constant
          body: >
            {
             "ok": true
            }
          requestConstraints:
            - kind: queryMatches
              expectedQuery: "key=value2"
            - kind: pathMatches
              path: /request
    ...
```

##### dropRequest

The strategy that by default drops the connection on any request. Used to emulate the network problems.

No parameters.

Example:

```yaml
  ...
  mocks:
    service1:
      strategy: dropRequest
    ...
```

##### delay

Waits for a fixed duration before sending the HTTP status, headers, and body. To simulate a timeout, set `duration` longer than the HTTP timeout of the client calling the mock. If the client cancels the request, the mock stops waiting.

- `duration` is required and must be a positive Go duration string such as `2s` or `250ms`.
- `body` is optional and defaults to an empty string.
- `statusCode` is optional and defaults to `200`.
- `headers` optionally sets response headers.

```yaml
mocks:
  service1:
    strategy: delay
    duration: 2s
    statusCode: 200
    headers:
      Content-Type: application/json
    body: '{"status":"ok"}'
```

##### randomDelay

Samples a delay for each request before sending the HTTP status, headers, and body. It accepts the same optional `body`, `statusCode`, and `headers` as `delay`.

- `uniform` samples between `lower` and `upper`, both inclusive. Use nonnegative Go duration strings and set `upper` at least as high as `lower`.
- `lognormal` uses a positive Go duration string for `median` and a positive number for `sigma`. Larger `sigma` values produce a longer tail. With an optional `maxValue` at least as high as `median`, samples above that duration are drawn again.

```yaml
mocks:
  service1:
    strategy: randomDelay
    delayDistribution:
      type: uniform
      lower: 100ms
      upper: 300ms
    body: '{"status":"ok"}'
```

##### chunkedDribbleDelay

Flushes the HTTP status and headers first, then sends the response body in `numberOfChunks` parts over `totalDuration`. For example, three chunks over `900ms` are sent at approximately `300ms`, `600ms`, and `900ms` after the headers. This lets you test a timeout while the client reads the response body.

- `body` is a required nonempty string.
- `numberOfChunks` is a required positive integer up to the body length in bytes.
- `totalDuration` is a required positive Go duration string.
- `statusCode` defaults to `200`. `headers` optionally sets response headers.

```yaml
mocks:
  service1:
    strategy: chunkedDribbleDelay
    numberOfChunks: 3
    totalDuration: 900ms
    headers:
      Content-Type: text/plain
    body: Hello world
```

#### Global mock delays (mockSettings)

Put `mockSettings` next to `mocks` to set a default delay for all mock services in the test case. Choose either `fixedDelay` or `delayDistribution`. A response using `delay` or `randomDelay` overrides that default. With `chunkedDribbleDelay`, the global delay runs before the headers and `totalDuration` runs after them.

To wait `250ms` before every response that uses the default delay, configure `fixedDelay` with a positive Go duration.

```yaml
mockSettings:
  fixedDelay: 250ms
mocks:
  service1:
    strategy: constant
    body: OK
```

To sample a new delay for each request that uses the default, configure `delayDistribution` with either distribution supported by `randomDelay`.

```yaml
mockSettings:
  delayDistribution:
    type: lognormal
    median: 150ms
    sigma: 0.4
    maxValue: 1s
mocks:
  service1:
    strategy: constant
    body: OK
```

The [runnable example](examples/mock-network-delays) exercises all four configurations, including timeouts while waiting for headers and while reading the body.

```sh
go test ./examples/mock-network-delays
```

#### Calls count

You can define, how many times each mock or mock resource must be called (using `uriVary`). If the actual number of calls is different from expected, the test will be considered failed.

Example:

```yaml
  ...
  mocks:
    service1:
      # must be called exactly one time
      calls: 1
      strategy: file
      filename: responses/books_list.json
  ...
```

```yaml
  ...
  mocks:
    service1:
      strategy: uriVary
      uris:
        /shelf/books:
          # must be called exactly one time
          calls: 1
          strategy: file
          filename: responses/books_list.json
  ...
```

## Asynchronous assertions

Use `eventually` on a read-only `dbChecks` query or a mock definition with a positive
`calls` count. Gonkey sends the HTTP request once. It checks the condition immediately,
then polls until it succeeds or reaches its own deadline.

```yaml
- name: Process order
  method: POST
  path: /orders/123
  response:
    201: '{}'
  dbChecks:
    - dbName: postgres
      dbQuery: SELECT status FROM orders WHERE id = 123
      dbResponse: ['{"status":"processed"}']
      eventually: {timeout: 5s, interval: 100ms}
  mocks:
    notification:
      strategy: constant
      body: '{}'
      calls: 1
      eventually: {timeout: 3s}
```

Choose a timeout that covers the expected processing delay and an interval the storage can
sustain. Both use Go duration syntax. The default interval is the smaller of 100ms and
the timeout. Checks run sequentially. Nested mock definitions may set their own policies.
Excess calls and request constraint violations fail the assertion. Gonkey validates the
counts again at scenario completion. Calls arriving later fall outside the assertion.

Active `retry` repeats the HTTP request and cannot be combined with `eventually`.
Fixtures, scripts and variable generation run once. Top-level `dbQuery` remains synchronous.
Custom storage checkers may implement `checker.ContextChecker` to interrupt a query at the
deadline. A blocking adapter without context support can overrun the timeout.

Each entry in `cases` inherits the configured assertions. Mock waits run before
database checks so that captured variables can be used in a query. A policy applies
only to the definition where it appears, including children of `uriVary`,
`methodVary`, `sequence` and `basedOnRequest`. Each timeout starts with that
assertion's first attempt. Use `-v` in the CLI for successful wait summaries.
Failures include the attempt count, elapsed time and last observation.

#### Storage and Go API

Use `gonkey.WithSQL` for PostgreSQL and MySQL. The pgx, ClickHouse, MongoDB,
Aerospike, Redis and Valkey modules expose `NewChecker` for the `Checker` field of
`gonkey.Storage`. For Redis and Valkey, `dbQuery` is the literal key passed to
`GET` on the selected database. A missing key returns zero rows. A present key
returns one JSON object containing the string value.

```yaml
dbChecks:
  - dbName: cache
    dbQuery: "order:123:status"
    dbResponse: ['{"value":"processed"}']
    eventually: {timeout: 2s}
```

Register the client using `gonkey.WithStorage("cache", gonkey.Storage{Checker: redisStorage.NewChecker(client)})`
or the equivalent Valkey constructor. In the CLI, select `-db-type redis` with
`-redis_url` or `-db-type valkey` with `-valkey_url`.

When constructing a `models.DatabaseCheck` in Go, set `Eventually` to
`&models.EventuallyPolicy{Timeout: 5*time.Second, Interval: 100*time.Millisecond}`.
A custom checker's `Check` or `CheckContext` receives one routed check per attempt.
Return mismatches in the first result (`[]error`) and execution failures in the second
(`error`). Append the observed rows to `result.DatabaseResult` for reporting. The
runner keeps only the last observation. The author of a scenario is responsible for
using read-only queries, including in custom adapters.

## Retry policy

Use `retry` to poll an endpoint until all test checks pass.

```yaml
- name: Check that the event has arrived
  pause: 10
  retry:
    count: 10
    frequency: 2s
  method: GET
  path: /v1/event/{{ $newEventID }}
  response:
    200: '{"state": "ready"}'
```

`count` is the maximum number of additional attempts. It defaults to zero. `frequency` is the
wait after a failed attempt, expressed as a Go duration such as `500ms` or `2s`. It defaults to zero.
Each case in `cases` inherits the policy and has its own retry limit.

Gonkey loads fixtures and mock definitions, runs `beforeScript`, and applies the initial `pause`
in seconds once per case. Each retry sends a fresh HTTP request, runs `afterRequestScript`, and
repeats the checks. Mock call counts and captured variables are reset before each retry.
Execution errors, such as a transport error or a failed script, end the test immediately.
The final attempt supplies the reported result and the variables available to later tests.

## Shell scripts usage

When the test is ran, operations are performed in the following order:

1. Fixtures load
2. Mocks setup
3. beforeScript execute
4. HTTP-request sent
5. afterRequestScript execute
6. The checks are ran

### Script definition

To define the script you need to provide 2 parameters:

- `path` (mandatory) - string with a path to the script file.
- `timeout` - time in seconds, is responsible for stopping the script on timeout. The default value is `3`.

Example:

```yaml
  ...
  afterRequestScript:
    path: './cli_scripts/cmd_recalculate.sh'
    # the timeout will be equal 10s
    timeout: 10
  ...
```

```yaml
  ...
  beforeScript:
    path: './cli_scripts/cmd_recalculate.sh'
    # the timeout will be equal 10s
    timeout: 10
  ...
```

```yaml
  ...
  beforeScript:
    path: './cli_scripts/cmd_recalculate.sh'
    # the timeout will equal 3s
  ...
```

### Running a script with parameterization

When tests use parameterized requests, it's possible to use different scripts for each test run.

Example:

```yaml
  ...
  beforeScript:
    path: |
      ./cli_scripts/{{.file_name}}
  ...
  cases:
    - requestArgs:
        customer_id: 1
        customer_email: "customer_1_recalculate@lamoda.ru"
      responseArgs:
        200:
          rrr: 1
          in_transit: 1
      beforeScriptArgs:
        file_name: "cmd_recalculate_customer_1.sh"
```

## A DB query

After HTTP request execution you can run an SQL query to DB to check the data changes.
The response can contain several records. Those records are compared to the expected list of records.

### Test Format

You can use legacy style for run sql queries, like this:

```yaml
- name: my test
  ...
  dbQuery: >
    SELECT ...
  dbResponse:
    - ...
    - ...
```

But, for now, already acceptable style is:

```yaml
- name: my test
  ...
  dbChecks:
    - dbQuery: >
        SELECT ...
      dbResponse:
        - ...
```

With second variant, you can run any amount of needed queries, after test case runned.
*NOTE*: All mentioned below techniques are still work with both variants of query format.

### Query definition

Query is a SELECT that returns any number of strings.

- `dbQuery` - a string that contains an SQL query.

Example:

```yaml
  ...
  dbQuery: >
    SELECT code, purchase_date, partner_id FROM mark_paid_schedule AS m WHERE m.code = 'GIFT100000-000002'
  ...
```

### Definition of DB request response

The response is a list of JSON objects that the DB request should return.

- `dbResponse` - a string that contains a list of JSON objects.

Example:

```yaml
  ...
  dbResponse:
    - '{"code":"GIFT100000-000002","purchase_date":"2330-02-02T13:15:11.912874","partner_id":1}'
    - '{"code":"GIFT100000-000003","purchase_date":"2330-02-02T13:15:11.912874","partner_id":1}'
    - '{"code":"$matchRegexp(GIFT([0-9]{6})-([0-9]{6}))","purchase_date":"2330-02-02T13:15:11.912874","partner_id":1}'
```

As you can see in this example, you can use Regexp for checking db response body.

```yaml
  ...
  dbResponse:
    # empty list
```

### DB request parameterization

As well as with the HTTP request body, we can use parameterized requests.

Example:

```yaml
  ...
    dbQuery: >
      SELECT code, partner_id FROM mark_paid_schedule AS m WHERE DATE(m.purchase_date) BETWEEN '{{ .fromDate }}' AND '{{ .toDate }}'

    dbResponse:
      - '{"code":"{{ .cert1 }}","partner_id":1}'
      - '{"code":"{{ .cert2 }}","partner_id":1}'
  ...
    cases:
      ...
      dbQueryArgs:
        fromDate: "2330-02-01"
        toDate: "2330-02-05"
      dbResponseArgs:
        cert1: "GIFT100000-000002"
        cert2: "GIFT100000-000003"
```

When different tests contain different number of records, you can redefine the response for a specific test as a whole, while continuing to use a template with parameters in others.

Example:

```yaml
  ...
    dbQuery: >
      SELECT code, partner_id FROM mark_paid_schedule AS m WHERE DATE(m.purchase_date) BETWEEN '{{ .fromDate }}' AND '{{ .toDate }}'

    dbResponse:
      - '{"code":"{{ .cert1 }}","partner_id":1}'
  ...
    cases:
      ...
      dbQueryArgs:
        fromDate: "2330-02-01"
        toDate: "2330-02-05"
      dbResponseArgs:
        cert1: "GIFT100000-000002"
      ...
      dbQueryArgs:
        fromDate: "2330-02-01"
        toDate: "2330-02-05"
      dbResponseFull:
        - '{"code":"GIFT100000-000002","partner_id":1}'
        - '{"code":"GIFT100000-000003","partner_id":1}'
```

### Ignoring ordering in DB response

You can use `ignoreDbOrdering` flag in `comparisonParams` section to toggle DB response ordering ignore feature.
This can be used to bypass using `ORDER BY` operators in query.

- `ignoreDbOrdering` - true/false value.

Example:

```yaml
  comparisonParams:
    ignoreDbOrdering: true
  ...
  dbQuery: >
    SELECT id, name, surname FROM users LIMIT 2
    
  dbResponse:
    - '{ "id": 2, "name": "John", "surname": "Doe" }'
    - '{ "id": 1, "name": "Jane", "surname": "Doe" }'
```

## JSON-schema

Use [file with schema](https://raw.githubusercontent.com/lamoda/gonkey/master/gonkey.json) to add syntax highlight to your favourite IDE and write Gonkey tests more easily.

It adds in-line documentation and auto-completion to any IDE that supports it.

Example in Jetbrains IDE:
![Example Jetbrains](https://i.imgur.com/oYuPuR3.gif)

Example in VSCode IDE:
![Example Jetbrains](https://i.imgur.com/hBIGjP9.gif)

### Setup in Jetbrains IDE

Download [file with schema](https://raw.githubusercontent.com/lamoda/gonkey/master/gonkey.json).
Open preferences File->Preferences
In Languages & Frameworks > Schemas and DTDs > JSON Schema Mappings

![Jetbrains IDE Settings](https://i.imgur.com/xkO22by.png)

Add new schema

![Add schema](https://i.imgur.com/XHw14GJ.png)

Specify schema name, schema file, and select Schema version: Draft 7

![Name, file, version](https://i.imgur.com/LfJfis0.png)

After that add mapping. You can choose from single file, directory, or file mask.

![Mapping](https://i.imgur.com/iFjm0Ld.png)

Choose what suits you best.

![Mapping pattern](https://i.imgur.com/WIK6sZW.png)

Save your preferences. If you done everything right, you should not see No JSON Schema in bottom right corner

![No Schema](https://i.imgur.com/zLqv1Zv.png)

Instead, you should see your schema name

![Schema Name](https://i.imgur.com/DDXdCO7.png)

### Setup is VSCode IDE

At first, you need to download YAML Language plugin
Open Extensions by going to Code(File)->Preferences->Extensions

![VSCode Preferences](https://i.imgur.com/X7bk5Kh.png)

Look for YAML and install YAML Language Support by Red Hat

![Yaml Extension](https://i.imgur.com/57onioF.png)

Open Settings by going to Code(File)->Preferences->Settings

Open Schema Settings by typing YAML:Schemas and click on *Edit in settings.json*
![Yaml link](https://i.imgur.com/IEwxWyG.png)

Add file match to apply the JSON on YAML files.

```
"yaml.schemas": {
  "C:\\Users\\Leo\\gonkey.json": ["*.gonkey.yaml"]          
}
```

In the example above the JSON schema stored in C:\Users\Leo\gonkey.json will be applied on all the files that ends with .gonkey.yaml

## Kafka

`go get github.com/lamoda/gonkey/v2/storage/kafka`

Configure bootstrap brokers with `-kafka-brokers localhost:9092` or `gonkey.WithStorage("kafka", gonkey.Storage{Preparer: kafka.New("localhost:9092")})`. Before each HTTP attempt, Gonkey snapshots the end offsets of the expected topics and publishes the input records in order. After the response it waits for one new record per expectation, in any order. Values match byte for byte. Omit the key to accept any key. The timeout defaults to 10s each for setup and verification. Use existing topics and plaintext brokers.

```yaml
- name: Process order
  method: POST
  path: /orders/42/process
  dbChecks:
    - dbName: kafka
      options:
        timeout: 5s
        publish:
          - topic: orders.input
            key: "42"
            value: '{"id":42}'
        expect:
          - topic: orders.processed
            key: "42"
            value: '{"id":42,"status":"done"}'
  response:
    204: ""
```
