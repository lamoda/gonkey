package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/aerospike/aerospike-client-go/v5"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"github.com/valkey-io/valkey-go"

	"github.com/lamoda/gonkey/v2/checker/response_body"
	"github.com/lamoda/gonkey/v2/checker/response_db"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/models"
	"github.com/lamoda/gonkey/v2/output/allure_report"
	"github.com/lamoda/gonkey/v2/output/console_colored"
	"github.com/lamoda/gonkey/v2/runner"
	aerospikeAdapter "github.com/lamoda/gonkey/v2/storage/aerospike"
	clickhouseStorage "github.com/lamoda/gonkey/v2/storage/clickhouse"
	"github.com/lamoda/gonkey/v2/storage/kafka"
	redisLoader "github.com/lamoda/gonkey/v2/storage/redis"
	valkeyLoader "github.com/lamoda/gonkey/v2/storage/valkey"
	"github.com/lamoda/gonkey/v2/testloader/yaml_file"
	"github.com/lamoda/gonkey/v2/variables"
)

type config struct {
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

const clickhouseType = "clickhouse"

func main() {
	cfg := getConfig()
	validateConfig(&cfg)

	storages := initStorages(cfg)
	ctx := context.Background()

	testHandler := runner.NewConsoleHandler()
	fixturesLoader := initLoaders(ctx, storages, cfg)

	proxyURL, err := proxyURLFromEnv()
	if err != nil {
		log.Fatal(err)
	}

	testsRunner := initRunner(cfg, fixturesLoader, testHandler, proxyURL)

	consoleOutput := console_colored.NewOutput(cfg.Verbose)
	testsRunner.AddOutput(consoleOutput)

	addCheckers(ctx, testsRunner, storages)

	// Setup Allure reporting based on format
	var allureOutputV1 *allure_report.AllureReportOutput
	var allureOutputV2 *allure_report.Allure2Output

	if cfg.Allure {
		switch cfg.AllureFormat {
		case "v1", "xml":
			// Legacy XML format (Allure 1.x)
			allureOutputV1 = allure_report.NewOutput("Gonkey", "./allure-results")
			testsRunner.AddOutput(allureOutputV1)
		case "v2", "json", "":
			// Modern JSON format (Allure 2.x) - default
			allureOutputV2 = allure_report.NewAllure2Output("./allure-results")
			testsRunner.AddOutput(allureOutputV2)
		default:
			log.Fatalf("unknown allure format: %s (supported: v1, v2, xml, json)", cfg.AllureFormat)
		}
	}

	err = testsRunner.Run()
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

	// Finalize Allure reports
	if allureOutputV1 != nil {
		allureOutputV1.Finalize()
	}
	if allureOutputV2 != nil {
		allureOutputV2.Finalize()
	}

	summary := testHandler.Summary()
	consoleOutput.ShowSummary(summary)
	if !summary.Success {
		os.Exit(1)
	}
}

func initStorages(cfg config) storages {
	switch cfg.DbType {
	case fixtures.RedisParam:
		options, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Fatal("redis_url attribute is not a valid URL")
		}
		options.ContextTimeoutEnabled = true

		return storages{redis: redis.NewClient(options)}
	case fixtures.ValkeyParam:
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

func initLoaders(ctx context.Context, storages storages, cfg config) fixtures.Loader {
	if cfg.FixturesLocation == "" {
		return nil
	}

	var fixturesLoader fixtures.Loader
	switch {
	case storages.clickhouse != nil:
		fixturesLoader = clickhouseStorage.NewLoader(ctx, storages.clickhouse, cfg.FixturesLocation, cfg.Debug)
	case storages.aerospike != nil:
		fixturesLoader = aerospikeAdapter.NewLoader(
			storages.aerospike,
			cfg.FixturesLocation,
			cfg.Debug,
		)
	case storages.db != nil:
		fixturesLoader = fixtures.NewLoader(&fixtures.Config{
			DB:       storages.db,
			Location: cfg.FixturesLocation,
			Debug:    cfg.Debug,
			DbType:   fixtures.FetchDbType(cfg.DbType),
		})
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

func addCheckers(ctx context.Context, r *runner.Runner, storages storages) {
	r.AddCheckers(response_body.NewChecker())
	if storages.redis != nil {
		r.AddCheckers(redisLoader.NewChecker(storages.redis))
	}
	if storages.valkey != nil {
		r.AddCheckers(valkeyLoader.NewChecker(storages.valkey))
	}
	if storages.clickhouse != nil {
		r.AddCheckers(clickhouseStorage.NewChecker(ctx, storages.clickhouse))
	}
	if storages.db != nil {
		r.AddCheckers(response_db.NewChecker(storages.db))
	} else if storages.aerospike != nil {
		r.AddCheckers(aerospikeAdapter.NewChecker(storages.aerospike))
	}
}

func initRunner(
	cfg config,
	fixturesLoader fixtures.Loader,
	handler *runner.ConsoleHandler,
	proxyURL *url.URL,
) *runner.Runner {
	var adapters map[string]models.StoragePreparer
	if cfg.KafkaBrokers != "" {
		adapters = map[string]models.StoragePreparer{"kafka": kafka.New(strings.Split(cfg.KafkaBrokers, ",")...)}
	}

	return runner.New(
		&runner.Config{
			Preparers:      adapters,
			Host:           cfg.Host,
			FixturesLoader: fixturesLoader,
			Variables:      variables.New(),
			HTTPProxyURL:   proxyURL,
		},
		yaml_file.NewLoader(cfg.TestsLocation),
		handler.HandleTest,
	)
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
		db, err := sql.Open("postgres", cfg.DbDsn)
		if err != nil {
			log.Fatal(err)
		}

		return db
	}

	return nil
}

func getConfig() config {
	cfg := config{}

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
		fixtures.PostgresParam,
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

func proxyURLFromEnv() (*url.URL, error) {
	if os.Getenv("HTTP_PROXY") != "" {
		httpURL, err := url.Parse(os.Getenv("HTTP_PROXY"))
		if err != nil {
			return nil, err
		}

		return httpURL, nil
	}

	return nil, nil
}
