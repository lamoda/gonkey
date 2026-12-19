// Package gonkey runs YAML functional tests against HTTP services.
package gonkey

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/mocks"
)

// Option configures Run and RunTests.
type Option func(*runOptions) error

type runOptions struct {
	html                    *HTMLReportOptions
	config                  runnerConfig
	testsDir                string
	noSubtests              bool
	checkers                []Checker
	output                  Output
	labels                  []AllureLabel
	allureDir, allureFormat string
	storages                storageRegistry
}

// RunTests loads YAML scenarios from testsPath and executes them against baseURL.
func RunTests(t *testing.T, baseURL, testsPath string, options ...Option) {
	t.Helper()

	opts, err := configure(t.Context(), baseURL, testsPath, options)
	if err != nil {
		t.Fatal(err)
	}
	opts.runWithTesting(t)
}

// Run executes scenarios without testing.T. Assertion failures are counted in
// Summary. Configuration and execution errors stop the run and return an error.
func Run(ctx context.Context, baseURL, testsPath string, options ...Option) (*Summary, error) {
	opts, err := configure(ctx, baseURL, testsPath, options)
	if err != nil {
		return nil, err
	}
	summary := &Summary{Success: true}
	r := opts.runner(summary.handleTest)
	if err := opts.execute(r); err != nil {
		return nil, err
	}

	return summary, nil
}

func configure(ctx context.Context, baseURL, testsPath string, options []Option) (*runOptions, error) {
	opts := runOptions{
		config:   runnerConfig{Host: baseURL, Context: ctx, Variables: newVariables()},
		testsDir: testsPath,
		storages: storageRegistry{byName: make(map[string]Storage)},
	}

	for _, option := range options {
		if err := option(&opts); err != nil {
			return nil, err
		}
	}

	if name := opts.storages.defaultName; name != "" {
		if _, ok := opts.storages.byName[name]; !ok {
			return nil, fmt.Errorf("default storage %q is not registered", name)
		}
	}

	if proxy := os.Getenv("HTTP_PROXY"); proxy != "" {
		u, err := url.Parse(proxy)
		if err != nil {
			return nil, err
		}
		opts.config.HTTPProxyURL = u
	}

	if services := opts.config.Mocks; services != nil {
		opts.config.MocksLoader = mocks.NewLoader(services)
		registerMocksEnvironment(services)
	}

	return &opts, nil
}

func (opts *runOptions) runner(handler testHandler) *scenarioRunner {
	loader := newYAMLLoader(opts.testsDir)
	loader.fileFilter = os.Getenv("GONKEY_FILE_FILTER")
	r := newRunner(&opts.config, loader, handler)
	r.storages = opts.storages
	r.html = opts.html
	r.AddCheckers(bodyChecker{}, headerChecker{}, opts.storages)
	r.AddCheckers(opts.checkers...)
	if opts.output != nil {
		r.AddOutput(opts.output)
	}

	return r
}

// WithStorage registers fixture loading and check capabilities under name.
func WithStorage(name string, storage Storage) Option {
	return func(opts *runOptions) error {
		if name == "" {
			return errors.New("storage name is required")
		}

		if storage.Fixtures == nil && storage.Checker == nil && storage.Preparer == nil {
			return fmt.Errorf("storage %q requires a fixture loader, checker, or preparer", name)
		}

		if _, ok := opts.storages.byName[name]; ok {
			return fmt.Errorf("storage %q is already registered", name)
		}

		opts.storages.byName[name] = storage

		return nil
	}
}

// WithDefaultStorage selects the storage for fixtures and database checks without a name.
func WithDefaultStorage(name string) Option {
	return func(opts *runOptions) error {
		if name == "" {
			return errors.New("default storage name is required")
		}

		opts.storages.defaultName = name

		return nil
	}
}

// WithSQL registers a PostgreSQL or MySQL checker and, when fixturesDir is set, a fixture loader.
func WithSQL(name string, db *sql.DB, dbType SQLDialect, fixturesDir string) Option {
	return func(opts *runOptions) error {
		if db == nil {
			return fmt.Errorf("SQL storage %q requires a database connection", name)
		}

		if dbType != Postgres && dbType != MySQL {
			return fmt.Errorf("SQL storage %q has unsupported database type %d", name, dbType)
		}

		storage := Storage{Checker: newSQLChecker(db, dbType)}
		if fixturesDir != "" {
			storage.Fixtures = newFixtureLoader(db, dbType, fixturesDir, os.Getenv("GONKEY_DEBUG") != "")
		}

		if opts.storages.dialects == nil {
			opts.storages.dialects = map[string]string{}
		}
		opts.storages.dialects[name] = map[SQLDialect]string{Postgres: "PostgreSQL", MySQL: "MySQL"}[dbType]

		return WithStorage(name, storage)(opts)
	}
}

func registerMocksEnvironment(m *mocks.Mocks) {
	names := m.GetNames()
	for _, n := range names {
		varName := "GONKEY_MOCK_" + strings.ToUpper(n)
		os.Setenv(varName, m.Service(n).ServerAddr())
	}
}

// WithMocks configures the mock services available to scenarios.
func WithMocks(services *mocks.Mocks) Option {
	return func(opts *runOptions) error {
		opts.config.Mocks = services
		return nil
	}
}

// WithCheckers appends checkers that receive the whole test after built-in checks.
func WithCheckers(checkers ...Checker) Option {
	return func(opts *runOptions) error {
		opts.checkers = append(opts.checkers, checkers...)
		return nil
	}
}

// WithOutput replaces the default testing output.
func WithOutput(out Output) Option {
	return func(opts *runOptions) error {
		opts.output = out
		return nil
	}
}

// WithVariableFunctions registers functions callable from scenario variables.
func WithVariableFunctions(functions map[string]VariableFunction) Option {
	return func(opts *runOptions) error {
		opts.config.VariableFunctions = functions
		return nil
	}
}

// WithoutSubtests runs cases directly on t, for example inside testing/synctest.Test.
func WithoutSubtests() Option {
	return func(opts *runOptions) error {
		opts.noSubtests = true
		return nil
	}
}
