package gonkey

import (
	"context"
	"errors"
	"fmt"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/variables"
)

// Storage provides fixture loading, database checks, or both.
// A storage checker receives one routed database check at a time. Gonkey
// repeats checks with an eventually policy only on returned mismatches.
// Implement checker.ContextChecker to interrupt blocking reads at the deadline.
type Storage struct {
	Preparer models.StoragePreparer
	Fixtures fixtures.Loader
	Checker  checker.CheckerInterface
}

type storageRegistry struct {
	byName      map[string]Storage
	defaultName string
}

func (r storageRegistry) Check(test *models.Test, result *models.Result) ([]error, error) {
	return r.CheckContext(context.Background(), test, result)
}

func (r storageRegistry) CheckContext(ctx context.Context, test *models.Test, result *models.Result) ([]error, error) {
	var mismatches []error
	for _, check := range test.AllDatabaseChecks() {
		storage, name, err := r.lookup(check.Name)
		if err != nil {
			return nil, fmt.Errorf("database check in test %q: %w", test.Name, err)
		}

		if storage.Checker == nil {
			return nil, fmt.Errorf("storage %q does not support database checks in test %q", name, test.Name)
		}

		if check.Eventually != nil {
			check.Name = name
		}
		errs, err := checker.CheckDatabase(ctx, storage.Checker, test, result, check)
		if err != nil {
			return nil, fmt.Errorf("database check on storage %q in test %q: %w", name, test.Name, err)
		}

		mismatches = append(mismatches, errs...)
	}

	return mismatches, nil
}

func (r storageRegistry) loadFixtures(test *models.Test) error {
	return r.loadWithVariables(test, nil)
}
func (r storageRegistry) loadWithVariables(test *models.Test, vars *variables.Variables) error {
	requests := test.FixturesListMultiDb
	if len(test.FixtureFiles) > 0 {
		requests = append(models.FixturesMultiDb{{Files: test.FixtureFiles}}, requests...)
	}

	// Load each storage once. Some loaders clear their data before loading files.
	batches := make(models.FixturesMultiDb, 0, len(requests))
	batchIndices := make(map[string]int, len(requests))
	for _, request := range requests {
		storage, name, err := r.lookup(request.DbName)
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
			batches = append(batches, models.Fixture{DbName: name})
		}
		batches[index].Files = append(batches[index].Files, request.Files...)
	}

	for _, batch := range batches {
		if err := fixtures.LoadWithVariables(r.byName[batch.DbName].Fixtures, batch.Files, vars); err != nil {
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
