// Package gonkey runs YAML functional tests against HTTP services.
package gonkey

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/internal/testrunner"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/output"
)

// VariableFunction generates a string value for a test variable.
type VariableFunction = testrunner.VariableFunction

// Option configures RunTests.
type Option func(*runOptions) error

type runOptions struct {
	config   testrunner.Config
	testing  testrunner.TestingOptions
	storages storageRegistry
}

// RunTests loads YAML scenarios from testsPath and executes them against baseURL.
func RunTests(t *testing.T, baseURL, testsPath string, options ...Option) {
	t.Helper()

	opts := runOptions{
		config:   testrunner.Config{Host: baseURL},
		testing:  testrunner.TestingOptions{TestsDir: testsPath},
		storages: storageRegistry{byName: make(map[string]Storage)},
	}

	for _, option := range options {
		if err := option(&opts); err != nil {
			t.Fatal(err)
		}
	}

	if name := opts.storages.defaultName; name != "" {
		if _, ok := opts.storages.byName[name]; !ok {
			t.Fatalf("default storage %q is not registered", name)
		}
	}

	opts.config.Preparers = make(map[string]models.StoragePreparer)
	for name, storage := range opts.storages.byName {
		opts.config.Preparers[name] = storage.Preparer
	}
	opts.config.Preparers[""] = opts.config.Preparers[opts.storages.defaultName]
	opts.testing.LoadFixtures = opts.storages.loadWithVariables

	testrunner.RunWithTesting(t, opts.config, opts.testing, opts.storages)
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
func WithSQL(name string, db *sql.DB, dbType fixtures.DbType, fixturesDir string) Option {
	return func(opts *runOptions) error {
		if db == nil {
			return fmt.Errorf("SQL storage %q requires a database connection", name)
		}

		if dbType != fixtures.Postgres && dbType != fixtures.Mysql {
			return fmt.Errorf("SQL storage %q has unsupported database type %d", name, dbType)
		}

		storage := Storage{Checker: response_db.NewCheckerWithDBType(db, dbType)}
		if fixturesDir != "" {
			storage.Fixtures = fixtures.NewLoader(&fixtures.Config{
				DB:       db,
				DbType:   dbType,
				Location: fixturesDir,
				Debug:    os.Getenv("GONKEY_DEBUG") != "",
			})
		}

		return WithStorage(name, storage)(opts)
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
func WithCheckers(checkers ...checker.CheckerInterface) Option {
	return func(opts *runOptions) error {
		opts.testing.Checkers = append(opts.testing.Checkers, checkers...)
		return nil
	}
}

// WithOutput replaces the default testing output.
func WithOutput(out output.OutputInterface) Option {
	return func(opts *runOptions) error {
		opts.testing.Output = out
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
		opts.testing.NoSubtests = true
		return nil
	}
}

// WithAllureLabels adds default Allure 2 labels. Scenario labels take precedence.
func WithAllureLabels(labels ...models.AllureLabel) Option {
	return func(opts *runOptions) error {
		for _, label := range labels {
			if label.Name != "" && label.Value != "" {
				opts.testing.AllureLabels = testrunner.UpsertAllureLabel(opts.testing.AllureLabels, label.Name, label.Value)
			}
		}

		return nil
	}
}
