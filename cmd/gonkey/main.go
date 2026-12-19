package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/aerospike/aerospike-client-go/v5"
	_ "github.com/go-sql-driver/mysql"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/valkey-io/valkey-go"

	"github.com/lamoda/gonkey/v2"
	aerospikeAdapter "github.com/lamoda/gonkey/v2/storage/aerospike"
	clickhouseStorage "github.com/lamoda/gonkey/v2/storage/clickhouse"
	"github.com/lamoda/gonkey/v2/storage/kafka"
	redisLoader "github.com/lamoda/gonkey/v2/storage/redis"
	valkeyLoader "github.com/lamoda/gonkey/v2/storage/valkey"
)

type config struct {
	HTML             bool
	HTMLDir          string
	KafkaBrokers     string
	Host             string
	TestsLocation    string
	DbDsn            string
	AerospikeHost    string
	RedisURL         string
	ValkeyURL        string
	FixturesLocation string
	EnvFile          string
	Allure           bool
	AllureFormat     string
	Verbose          bool
	Debug            bool
	DbType           string
}

type storages struct {
	db            *sql.DB
	aerospike     *aerospikeAdapter.Client
	clickhouse    clickhouse.Conn
	redis         *redis.Client
	valkey        valkey.Client
	valkeyOptions valkey.ClientOption
}

const mysqlType = "mysql"
const clickhouseType = "clickhouse"

func main() {
	cfg := getConfig()
	validateConfig(&cfg)

	storages := initStorages(cfg)
	ctx := context.Background()

	consoleOutput := &gonkey.ConsoleOutput{Verbose: cfg.Verbose}
	options := storageOptions(ctx, storages, cfg)
	options = append(options, gonkey.WithOutput(consoleOutput))
	if cfg.HTML {
		types := map[string]string{"kafka": "Kafka"}
		switch {
		case storages.db != nil:
		case storages.redis != nil:
			types["main"] = "Redis"
		case storages.valkey != nil:
			types["main"] = "Valkey"
		case storages.clickhouse != nil:
			types["main"] = "ClickHouse"
		case storages.aerospike != nil:
			types["main"] = "Aerospike"
		}
		options = append(options, gonkey.WithHTMLReport(gonkey.HTMLReportOptions{Directory: cfg.HTMLDir, StorageTypes: types}))
	}
	if cfg.Allure {
		options = append(options, gonkey.WithAllure("./allure-results", cfg.AllureFormat))
	}
	summary, err := gonkey.Run(ctx, cfg.Host, cfg.TestsLocation, options...)
	if storages.redis != nil {
		_ = storages.redis.Close()
	}
	if storages.valkey != nil {
		storages.valkey.Close()
	}
	if storages.clickhouse != nil {
		_ = storages.clickhouse.Close()
	}
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("\nsuccess %d, failed %d, skipped %d, broken %d, total %d\n",
		summary.Total-summary.Broken-summary.Failed-summary.Skipped, summary.Failed, summary.Skipped, summary.Broken, summary.Total)
	if !summary.Success {
		os.Exit(1)
	}
}

func initStorages(cfg config) storages {
	switch cfg.DbType {
	case "redis":
		options, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Fatal("redis_url attribute is not a valid URL")
		}
		options.ContextTimeoutEnabled = true

		return storages{redis: redis.NewClient(options)}
	case "valkey":
		options, err := valkey.ParseURL(cfg.ValkeyURL)
		if err != nil {
			log.Fatal("valkey_url attribute is not a valid URL")
		}
		client, err := valkey.NewClient(options)
		if err != nil {
			log.Fatal("Could not open Valkey: ", err)
		}

		return storages{valkey: client, valkeyOptions: options}
	case clickhouseType:
		options, err := clickhouse.ParseDSN(cfg.DbDsn)
		if err != nil {
			log.Fatal("Invalid ClickHouse DSN: ", err)
		}
		db, err := clickhouse.Open(options)
		if err != nil {
			log.Fatal("Could not open ClickHouse: ", err)
		}

		return storages{clickhouse: db}
	}

	return storages{
		db:        initDB(cfg),
		aerospike: initAerospike(cfg),
	}
}

func initLoaders(ctx context.Context, storages storages, cfg config) gonkey.FixtureLoader {
	if cfg.FixturesLocation == "" {
		return nil
	}

	var fixturesLoader gonkey.FixtureLoader
	switch {
	case storages.clickhouse != nil:
		fixturesLoader = clickhouseStorage.NewLoader(ctx, storages.clickhouse, cfg.FixturesLocation, cfg.Debug)
	case storages.aerospike != nil:
		fixturesLoader = aerospikeAdapter.NewLoader(
			storages.aerospike,
			cfg.FixturesLocation,
			cfg.Debug,
		)
	case storages.redis != nil:
		fixturesLoader = redisLoader.New(redisLoader.LoaderOptions{
			FixtureDir: cfg.FixturesLocation,
			Redis:      storages.redis.Options(),
		})
	case storages.valkey != nil:
		fixturesLoader = valkeyLoader.New(valkeyLoader.LoaderOptions{
			FixtureDir: cfg.FixturesLocation,
			Valkey:     storages.valkeyOptions,
		})
	default:
		log.Fatal(errors.New("you should specify db_dsn to load fixtures"))
	}

	return fixturesLoader
}

func validateConfig(cfg *config) {
	if cfg.Host == "" {
		log.Fatal(errors.New("service hostname not provided"))
	}
	if !strings.HasPrefix(cfg.Host, "http://") && !strings.HasPrefix(cfg.Host, "https://") {
		cfg.Host = "http://" + cfg.Host
	}
	cfg.Host = strings.TrimRight(cfg.Host, "/")

	if cfg.TestsLocation == "" {
		log.Fatal(errors.New("no tests location provided"))
	}

	if cfg.EnvFile != "" {
		if err := godotenv.Load(cfg.EnvFile); err != nil {
			log.Println(errors.New("can't load .env file"), err)
		}
	}
}

func storageOptions(ctx context.Context, clients storages, cfg config) []gonkey.Option {
	var options []gonkey.Option
	if cfg.KafkaBrokers != "" {
		options = append(options, gonkey.WithStorage("kafka", gonkey.Storage{Preparer: kafka.New(strings.Split(cfg.KafkaBrokers, ",")...)}))
	}
	if clients.db != nil {
		dialect := gonkey.Postgres
		if cfg.DbType == mysqlType {
			dialect = gonkey.MySQL
		}
		if cfg.Debug {
			os.Setenv("GONKEY_DEBUG", "1")
		}

		return append(options, gonkey.WithSQL("main", clients.db, dialect, cfg.FixturesLocation), gonkey.WithDefaultStorage("main"))
	}
	storage := gonkey.Storage{Fixtures: initLoaders(ctx, clients, cfg)}
	switch {
	case clients.redis != nil:
		storage.Checker = redisLoader.NewChecker(clients.redis)
	case clients.valkey != nil:
		storage.Checker = valkeyLoader.NewChecker(clients.valkey)
	case clients.clickhouse != nil:
		storage.Checker = clickhouseStorage.NewChecker(ctx, clients.clickhouse)
	case clients.aerospike != nil:
		storage.Checker = aerospikeAdapter.NewChecker(clients.aerospike)
	default:
		return options
	}

	return append(options, gonkey.WithStorage("main", storage), gonkey.WithDefaultStorage("main"))
}

func initAerospike(cfg config) *aerospikeAdapter.Client {
	if cfg.AerospikeHost != "" {
		address, port, namespace := parseAerospikeHost(cfg.AerospikeHost)
		client, err := aerospike.NewClient(address, port)
		if err != nil {
			log.Fatal("Couldn't connect to aerospike: ", err)
		}

		return aerospikeAdapter.New(client, namespace)
	}

	return nil
}

func initDB(cfg config) *sql.DB {
	if cfg.DbDsn != "" {
		var err error
		driver := "postgres"
		if cfg.DbType == mysqlType {
			driver = mysqlType
		}
		db, err := sql.Open(driver, cfg.DbDsn)
		if err != nil {
			log.Fatal(err)
		}

		return db
	}

	return nil
}

func getConfig() config {
	cfg := config{}
	flag.BoolVar(&cfg.HTML, "html-report", false, "Generate offline HTML report")
	flag.StringVar(&cfg.HTMLDir, "html-report-dir", "./gonkey-report", "HTML report directory")

	flag.StringVar(&cfg.KafkaBrokers, "kafka-brokers", "", "Comma-separated Kafka bootstrap brokers")
	flag.StringVar(&cfg.Host, "host", "", "Target system hostname")
	flag.StringVar(&cfg.TestsLocation, "tests", "", "Path to tests file or directory")
	flag.StringVar(&cfg.DbDsn, "db_dsn", "", "DSN for the fixtures database (WARNING! Db tables will be truncated)")
	flag.StringVar(
		&cfg.AerospikeHost,
		"aerospike_host",
		"",
		"Aerospike host for fixtures in form of 'host:port/namespace' (WARNING! Aerospike sets will be truncated)",
	)
	flag.StringVar(&cfg.RedisURL, "redis_url", "", "Redis server URL for fixtures and dbChecks")
	flag.StringVar(&cfg.ValkeyURL, "valkey_url", "", "Valkey server URL for fixtures and dbChecks")
	flag.StringVar(&cfg.FixturesLocation, "fixtures", "", "Path to fixtures directory")
	flag.StringVar(&cfg.EnvFile, "env-file", "", "Path to env-file")
	flag.BoolVar(&cfg.Allure, "allure", true, "Make Allure report")
	flag.StringVar(&cfg.AllureFormat, "allure-format", "v2", "Allure report format: v1/xml (legacy) or v2/json (default)")
	flag.BoolVar(&cfg.Verbose, "v", false, "Verbose output")
	flag.BoolVar(&cfg.Debug, "debug", false, "Debug output")
	flag.StringVar(
		&cfg.DbType,
		"db-type",
		"postgres",
		"Type of database (options: postgres, mysql, clickhouse, aerospike, redis, valkey)",
	)

	flag.Parse()

	// Allow overriding allure format via environment variable
	if envFormat := os.Getenv("GONKEY_ALLURE_FORMAT"); envFormat != "" {
		cfg.AllureFormat = envFormat
	}

	return cfg
}

func parseAerospikeHost(dsn string) (address string, port int, namespace string) {
	parts := strings.Split(dsn, "/")
	if len(parts) != 2 {
		log.Fatalf("couldn't parse aerospike host %v, should be in form of host:port/namespace", dsn)
	}
	namespace = parts[1]

	host := parts[0]
	hostParts := strings.Split(host, ":")
	address = hostParts[0]
	port, err := strconv.Atoi(hostParts[1])
	if err != nil {
		log.Fatal("couldn't parse port: " + parts[1])
	}

	return
}
