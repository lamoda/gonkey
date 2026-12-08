// Package parser loads fixtures in the shared Redis and Valkey YAML format.
package parser

import "github.com/lamoda/gonkey/v2/internal/keyvaluefixture"

type (
	Context         = keyvaluefixture.Context
	Fixture         = keyvaluefixture.Fixture
	Templates       = keyvaluefixture.Templates
	Database        = keyvaluefixture.Database
	Value           = keyvaluefixture.Value
	Keys            = keyvaluefixture.Keys
	KeyValue        = keyvaluefixture.KeyValue
	Hashes          = keyvaluefixture.Hashes
	HashRecordValue = keyvaluefixture.HashRecordValue
	HashValue       = keyvaluefixture.HashValue
	Sets            = keyvaluefixture.Sets
	SetRecordValue  = keyvaluefixture.SetRecordValue
	SetValue        = keyvaluefixture.SetValue
	Lists           = keyvaluefixture.Lists
	ListRecordValue = keyvaluefixture.ListRecordValue
	ListValue       = keyvaluefixture.ListValue
	ZSets           = keyvaluefixture.ZSets
	ZSetRecordValue = keyvaluefixture.ZSetRecordValue
	ZSetValue       = keyvaluefixture.ZSetValue
)

var (
	ErrFixtureNotFound  = keyvaluefixture.ErrFixtureNotFound
	ErrFixtureFileLoad  = keyvaluefixture.ErrFixtureFileLoad
	ErrFixtureParseFile = keyvaluefixture.ErrFixtureParseFile
)

func New(locations []string) *keyvaluefixture.FileParser {
	return keyvaluefixture.New(locations)
}

func NewContext() *Context      { return keyvaluefixture.NewContext() }
func Str(value string) Value    { return keyvaluefixture.Str(value) }
func Int(value int) Value       { return keyvaluefixture.Int(value) }
func Float(value float64) Value { return keyvaluefixture.Float(value) }
