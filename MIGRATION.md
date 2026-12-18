# Migrating to the Gonkey library API

This change removes import paths. Update Gonkey, the CLI and any optional adapters together. The examples use the current checkout's module path. A release under a new major version will need coordinated module paths, tags and requirements across the workspace.

## Running a suite

Use `gonkey.RunTests(t, server.URL, "cases", options...)` from Go tests. Each case runs as a subtest unless you pass `gonkey.WithoutSubtests()`. Pass the URL directly, including its scheme. Gonkey accepts either a YAML file or a directory.

For a command or service, use the same options with a context.

```go
summary, err := gonkey.Run(ctx, baseURL, "cases",
    gonkey.WithOutput(&gonkey.ConsoleOutput{Verbose: true}),
    gonkey.WithAllure("./allure-results", "v2"),
)
if err != nil {
    return err
}
if !summary.Success {
    return fmt.Errorf("%d scenarios failed", summary.Failed)
}
return nil
```

`Run` is silent by default. An assertion mismatch increments `Failed` and lets the suite continue. A configuration or execution error stops the run and returns a nil summary. Skipped and broken scenarios have separate counters. `RunTests` supplies testing output and reads `GONKEY_ALLURE_DIR` and `GONKEY_ALLURE_FORMAT` unless an explicit report option is present.

## Breaking changes

| Previous API | Replacement |
| --- | --- |
| `runner.RunWithTesting`, `runner.RunWithMultiDb`, parameter structs | `gonkey.RunTests` with options |
| `runner.New`, `Config`, handler and loader interfaces | `gonkey.Run` with a file or directory and options. Custom execution handlers and loaders have no direct replacement. |
| `runner.VariableFunction`, `variables` | `gonkey.VariableFunction` and `WithVariableFunctions`. The root handles scenario substitution and response parsing. |
| `models.Test`, `Result`, `DatabaseCheck`, `AllureLabel` and other extension data | Use the corresponding `gonkey` types. Use `[]gonkey.Fixture` for `FixturesMultiDb`. Read `CheckError.Category` and `.Identifier` directly. |
| `checker.CheckerInterface`, `checker.ContextChecker` | `gonkey.Checker`, `gonkey.ContextChecker`. Pass whole-scenario checks to `WithCheckers`. |
| `output.OutputInterface`, `output/console_colored` | `gonkey.Output`, `WithOutput`, `&gonkey.ConsoleOutput{}` |
| `output/allure_report` and report structures | `WithAllure(dir, "v1")` for XML or `WithAllure(dir, "v2")` for JSON. Gonkey finalizes reports. Pass package and testClass as named labels to `WithAllureLabels`. |
| `fixtures.DbType`, `fixtures.Postgres`, `fixtures.Mysql` | `gonkey.SQLDialect`, `gonkey.Postgres`, `gonkey.MySQL` |
| `fixtures.Loader`, `fixtures/multidb`, `response_db.NewMultiDbChecker` | `gonkey.FixtureLoader` and one `WithStorage` or `WithSQL` per name |
| `checker/response_db` adapter helpers | `gonkey.NewPostgresChecker`, `NewQueryChecker`, `NewKeyValueChecker` and `CheckRows`. Query callbacks receive a context. |
| `xmlparsing.Parse` | `compare.ParseXML` |
| `testloader`, `cmd_runner`, built-in HTTP checkers, database-specific parser packages | Scenario loading, scripts, default checks and fixture parsing run automatically. Their constructors are private. |

### Named storage

```go
gonkey.RunTests(t, server.URL, "cases",
    gonkey.WithSQL("main", postgresDB, gonkey.Postgres, "fixtures"),
    gonkey.WithSQL("billing", mysqlDB, gonkey.MySQL, "fixtures"),
    gonkey.WithStorage("cache", gonkey.Storage{Fixtures: loader, Checker: checker}),
    gonkey.WithDefaultStorage("main"),
)
```

The caller owns the database handles. Use an empty fixtures directory argument for checks only. Set a default for unqualified fixtures and queries. Gonkey batches fixture files by storage and routes each database assertion individually. A checker returns mismatches in `[]error` and terminal failures in `error`. Implement `CheckContext` as well as `Check` to interrupt blocking operations during polling.

The CLI now uses the library's header checks, storage routing and `GONKEY_FILE_FILTER`. Check suites that previously relied on ignored headers or missing storage configuration. The MySQL flag now selects the MySQL driver and requires its DSN format.

## Package boundaries

The old root delegated through a runner, loader, checker and output packages which exchanged shared models. The CLI assembled its own pipeline. Both entry points now configure one executor. YAML decoding, variable resolution, HTTP calls, retry, storage routing, checks and reporting are private implementation files in the root.

| Remaining package or module | Reason to keep it separate |
| --- | --- |
| `mocks` | Owns the lifecycle of mock HTTP services, which can run independently of a YAML suite. |
| `compare` | Provides structural comparison, XML normalization and query matching to both HTTP checks and mock constraints. |
| `fixtures/postgres` | Provides independent transactional fixture loading, reset options and the transaction contract shared with pgx. |
| `storage/aerospike`, `clickhouse`, `mongo`, `pgx`, `redis`, `valkey` | Each adapter isolates its own client dependency. The root imports none of them. |
| `storage/kafka` | Isolates the Kafka client and the per-attempt producer and consumer lifecycle. |
| `checker/addons/openapi2_compliance` | Optional Swagger schema validation and dependencies. |
| `cmd/gonkey` | Flag parsing, driver selection, client setup and process exit codes. |
| `examples/*`, `testdata/integration` | Executable usage examples and a separate real-service test module. |
| `variables` | Shared variable resolution for scenarios and storage fixture loaders. |
| `internal/fixtureengine` | Plans fixture dependencies and loads data using the storage adapters. |
| `internal/allure2` | Allure JSON results, steps and attachments. The legacy XML writer lives in the root package. |
| `internal/redisfixture` | One fixture grammar shared by Redis and Valkey without linking either driver. |
| `internal/eventually`, `internal/jsonpath`, `internal/yamlcompat`, `internal/color` | Shared polling, JSON path, YAML compatibility and terminal formatting used across package boundaries. |
| `internal/testutils` | Shared test assertions with no production dependencies on the test helpers. |
