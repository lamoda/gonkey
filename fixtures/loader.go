package fixtures

import (
	"database/sql"
	"strings"

	"github.com/lamoda/gonkey/v2/fixtures/mysql"
	"github.com/lamoda/gonkey/v2/fixtures/postgres"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/variables"
)

type DbType int

const (
	Postgres DbType = iota
	Mysql
	Aerospike
	Redis
	CustomLoader // using external loader if gonkey used as a library
	Valkey
)

const (
	PostgresParam  = "postgres"
	MysqlParam     = "mysql"
	AerospikeParam = "aerospike"
	RedisParam     = "redis"
	ValkeyParam    = "valkey"
)

type Config struct {
	DB            *sql.DB
	DbType        DbType
	Location      string
	Debug         bool
	FixtureLoader Loader
}

type Loader interface {
	Load(names []string) error
}

type LoaderMultiDb interface {
	Load(fixturesList models.FixturesMultiDb) error
}

func NewLoader(cfg *Config) Loader {
	if cfg.FixtureLoader != nil {
		return cfg.FixtureLoader
	}

	var loader Loader

	location := strings.TrimRight(cfg.Location, "/")

	switch cfg.DbType {
	case Postgres:
		loader = postgres.New(
			cfg.DB,
			location,
			cfg.Debug,
		)
	case Mysql:
		loader = mysql.New(
			cfg.DB,
			location,
			cfg.Debug,
		)
	case Aerospike, Redis, Valkey:
		panic("this storage requires its optional module and a custom fixture loader")
	case CustomLoader:
	default:
		panic("unknown db type")
	}

	return loader
}

func FetchDbType(dbType string) DbType {
	switch dbType {
	case PostgresParam:
		return Postgres
	case MysqlParam:
		return Mysql
	case AerospikeParam:
		return Aerospike
	case RedisParam:
		return Redis
	case ValkeyParam:
		return Valkey
	default:
		panic("unknown db type param")
	}
}

// LoadWithVariables optionally passes the test context to a fixture loader.
func LoadWithVariables[T any](loader interface{ Load(T) error }, names T, vars *variables.Variables) error {
	if l, ok := loader.(interface {
		LoadWithVariables(T, *variables.Variables) error
	}); ok && vars != nil {
		return l.LoadWithVariables(names, vars)
	}

	return loader.Load(names)
}
