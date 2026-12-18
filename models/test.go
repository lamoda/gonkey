package models

import (
	"slices"
	"time"

	"github.com/lamoda/gonkey/v2/compare"
	"github.com/lamoda/gonkey/v2/internal/eventually"
)

// Test is a test case after the loader has expanded its definition.
type Test struct {
	Name        string
	Description string
	Status      string
	Filename    string

	Method      string
	RequestURL  string
	QueryParams string
	Request     string
	Form        *Form
	Headers     map[string]string
	Cookies     map[string]string

	Responses        map[int]string
	ResponseHeaders  map[int]map[string]string
	ComparisonParams compare.Params

	FixtureFiles              []string
	FixturesListMultiDb       FixturesMultiDb
	MocksDefinition           map[string]any
	MockSettingsDefinition    map[string]any
	Pause                     int
	Retry                     RetryPolicy
	BeforeScript              string
	BeforeScriptTimeout       int
	AfterRequestScript        string
	AfterRequestScriptTimeout int

	Variables         map[string]string
	CombinedVariables map[string]string
	TypedVariables    map[string]any
	VariablesToSet    map[int]map[string]string

	DefaultDatabaseCheck DatabaseCheck // Top-level dbQuery and dbResponse.
	DatabaseChecks       []DatabaseCheck
	PreparedChecks       []PreparedStorageCheck
	Allure               *AllureMetadata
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

// RetryPolicy controls retries after a test check fails.
type RetryPolicy struct {
	Count     int           // Additional attempts after the initial request.
	Frequency time.Duration // Wait between attempts.
}

// EventuallyPolicy controls the deadline and polling interval of an assertion.
type EventuallyPolicy = eventually.Policy

type DatabaseCheck struct {
	Eventually *EventuallyPolicy
	Name       string
	Query      string
	Response   []string
}

// AllDatabaseChecks returns the default check followed by any additional checks.
func (t *Test) AllDatabaseChecks() []DatabaseCheck {
	if t.DefaultDatabaseCheck.Query == "" && t.DefaultDatabaseCheck.Response == nil {
		return t.DatabaseChecks
	}

	return append([]DatabaseCheck{t.DefaultDatabaseCheck}, t.DatabaseChecks...)
}

func (t *Test) Clone() *Test {
	res := *t
	res.PreparedChecks = slices.Clone(t.PreparedChecks)
	for i := range res.PreparedChecks {
		res.PreparedChecks[i].Options = cloneMap(t.PreparedChecks[i].Options)
	}
	res.DatabaseChecks = slices.Clone(t.DatabaseChecks)
	res.MocksDefinition = cloneMap(t.MocksDefinition)
	res.MockSettingsDefinition = cloneMap(t.MockSettingsDefinition)

	return &res
}

func cloneMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	cloned := make(map[string]any, len(values))
	for key, value := range values {
		cloned[key] = cloneValue(value)
	}

	return cloned
}

func cloneValue(value any) any {
	switch value := value.(type) {
	case map[string]any:
		return cloneMap(value)
	case []any:
		cloned := slices.Clone(value)
		for i, item := range value {
			cloned[i] = cloneValue(item)
		}

		return cloned
	default:
		return value
	}
}

type Form struct {
	Files  map[string]string `json:"files" yaml:"files"`
	Fields map[string]string `json:"fields" yaml:"fields"`
}

type Summary struct {
	Success bool
	Failed  int
	Skipped int
	Broken  int
	Total   int
}

type Fixture struct {
	DbName string   `json:"dbName" yaml:"dbName"`
	Files  []string `json:"files" yaml:"files"`
}

type FixturesMultiDb []Fixture
