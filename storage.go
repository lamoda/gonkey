package gonkey

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/lamoda/gonkey/v2/fixtures/postgres"
	"github.com/lamoda/gonkey/v2/internal/report"
	"github.com/lamoda/gonkey/v2/variables"
)

// Storage provides fixture loading, database checks, or both.
// A storage checker receives one routed database check at a time. Gonkey
// repeats checks with an eventually policy only on returned mismatches.
// Implement ContextChecker to interrupt blocking reads at the deadline.
type Storage struct {
	Preparer StoragePreparer
	Fixtures FixtureLoader
	Checker  Checker
}

// StoragePreparer opens a check before the HTTP attempt.
type StoragePreparer interface {
	Prepare(options map[string]any) (StorageAttempt, error)
}

// StorageAttempt checks the result with resolved variables and releases per-attempt resources.
type StorageAttempt interface {
	Expect(options map[string]any) error
	Close()
}

type PreparedStorageCheck struct {
	Name    string
	Options map[string]any
}

type Fixture struct {
	DbName string   `json:"dbName" yaml:"dbName"`
	Files  []string `json:"files" yaml:"files"`
}

type storageRegistry struct {
	dialects    map[string]string
	trace       *report.Trace
	byName      map[string]Storage
	defaultName string
}

func (r storageRegistry) Check(test *Test, result *Result) ([]error, error) {
	return r.CheckContext(context.Background(), test, result)
}

func (r storageRegistry) CheckContext(ctx context.Context, test *Test, result *Result) ([]error, error) {
	var mismatches []error
	for _, check := range test.AllDatabaseChecks() {
		storage, name, err := r.lookup(check.Name)
		if r.trace != nil && (err != nil || storage.Checker == nil) {
			r.trace.Add(report.Event{From: report.Client, To: report.Client,
				Label: "Unavailable check adapter · " + r.participant(check.Name), Status: report.Failed})
		}
		if err != nil {
			return nil, fmt.Errorf("database check in test %q: %w", test.Name, err)
		}

		if storage.Checker == nil {
			return nil, fmt.Errorf("storage %q does not support database checks in test %q", name, test.Name)
		}

		if check.Eventually != nil {
			check.Name = name
		}
		var i int
		if r.trace != nil {
			i = r.trace.Start(r.participant(name), operation(check.Query))
		}
		errs, err := checkDatabase(ctx, storage.Checker, test, result, check)
		r.trace.Finish(i, err != nil || len(errs) > 0)
		if err != nil {
			return nil, fmt.Errorf("database check on storage %q in test %q: %w", name, test.Name, err)
		}

		mismatches = append(mismatches, errs...)
	}

	return mismatches, nil
}

func (r storageRegistry) loadFixtures(test *Test) error {
	return r.loadWithVariables(test, nil)
}
func (r storageRegistry) loadWithVariables(test *Test, vars *variables.Variables) error {
	requests := test.FixturesListMultiDb
	if len(test.FixtureFiles) > 0 {
		requests = append([]Fixture{{Files: test.FixtureFiles}}, requests...)
	}

	// Load each storage once. Some loaders clear their data before loading files.
	batches := make([]Fixture, 0, len(requests))
	batchIndices := make(map[string]int, len(requests))
	for _, request := range requests {
		storage, name, err := r.lookup(request.DbName)
		if r.trace != nil && (err != nil || storage.Fixtures == nil) {
			r.trace.Add(report.Event{From: report.Client, To: report.Client,
				Label: "Unavailable fixture adapter · " + r.participant(request.DbName), Status: report.Failed})
		}
		if err != nil {
			return fmt.Errorf("fixtures in test %q: %w", test.Name, err)
		}
		if storage.Fixtures == nil {
			return fmt.Errorf("storage %q does not load fixtures in test %q", name, test.Name)
		}
		index, ok := batchIndices[name]
		if !ok {
			index = len(batches)
			batchIndices[name] = index
			batches = append(batches, Fixture{DbName: name})
		}
		batches[index].Files = append(batches[index].Files, request.Files...)
	}

	for _, batch := range batches {
		i := r.trace.Start(r.participant(batch.DbName), "Load fixtures")
		err := variables.LoadWithVariables(r.byName[batch.DbName].Fixtures, batch.Files, vars)
		r.trace.Finish(i, err != nil)
		if err != nil {
			return fmt.Errorf("cannot load fixtures on storage %q in test %q: %w", batch.DbName, test.Name, err)
		}
	}

	return nil
}

func (r storageRegistry) lookup(name string) (Storage, string, error) {
	if name == "" {
		name = r.defaultName
		if name == "" {
			return Storage{}, "", errors.New("no default storage configured")
		}
	}

	storage, ok := r.byName[name]
	if !ok {
		return Storage{}, "", fmt.Errorf("storage %q is not registered", name)
	}

	return storage, name, nil
}

// SQLDialect selects the SQL fixture and query implementation.
type SQLDialect int

const (
	Postgres SQLDialect = iota
	MySQL
)

// FixtureLoader loads the requested fixtures as a single batch.
type FixtureLoader interface{ Load(names []string) error }

func newFixtureLoader(db *sql.DB, dialect SQLDialect, dir string, debug bool) FixtureLoader {
	dir = strings.TrimRight(dir, "/")
	if dialect == MySQL {
		return newMySQLLoader(db, dir, debug)
	}

	return postgres.New(db, dir, debug)
}
