package gonkey

import (
	"slices"
	"strings"
	"testing"

	"github.com/lamoda/gonkey/v2/models"
)

type recordedFixtureLoads struct {
	batches [][]string
}

func (l *recordedFixtureLoads) Load(files []string) error {
	l.batches = append(l.batches, slices.Clone(files))
	return nil
}

func TestStorageFixturesCombineDefaultAndNamedFiles(t *testing.T) {
	main := &recordedFixtureLoads{}
	cache := &recordedFixtureLoads{}

	registry := storageRegistry{
		defaultName: "main",
		byName: map[string]Storage{
			"main":  {Fixtures: main},
			"cache": {Fixtures: cache},
		},
	}

	test := &models.Test{
		FixtureFiles: []string{"base"},
		FixturesListMultiDb: models.FixturesMultiDb{
			{DbName: "cache", Files: []string{"cache-data"}},
			{DbName: "main", Files: []string{"extra"}},
		},
	}

	if err := registry.loadFixtures(test); err != nil {
		t.Fatal(err)
	}

	if len(main.batches) != 1 || !slices.Equal(main.batches[0], []string{"base", "extra"}) {
		t.Errorf("default storage loads = %v, want one load of base and extra", main.batches)
	}

	if len(cache.batches) != 1 || !slices.Equal(cache.batches[0], []string{"cache-data"}) {
		t.Errorf("cache loads = %v, want one load of cache-data", cache.batches)
	}
}

func TestStorageRejectsUnsupportedDatabaseChecks(t *testing.T) {
	registry := storageRegistry{byName: map[string]Storage{
		"cache": {Fixtures: &recordedFixtureLoads{}},
	}}

	for _, tc := range []struct {
		name string
		want string
	}{
		{"", "no default storage configured"},
		{"missing", `storage "missing" is not registered`},
		{"cache", `storage "cache" does not support database checks`},
	} {
		t.Run(tc.want, func(t *testing.T) {
			test := &models.Test{
				Name:           "example",
				DatabaseChecks: []models.DatabaseCheck{{Name: tc.name, Query: "query"}},
			}
			if _, err := registry.Check(test, &models.Result{}); err == nil || !strings.Contains(err.Error(), tc.want) ||
				!strings.Contains(err.Error(), test.Name) {
				t.Fatalf("error = %v, want %q and the case name", err, tc.want)
			}
		})
	}
}
