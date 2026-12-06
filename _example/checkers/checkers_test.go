package checkers_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	aerospikeClient "github.com/aerospike/aerospike-client-go/v5"
	_ "github.com/lib/pq"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/lamoda/gonkey/v2/checker"
	openapiCompliance "github.com/lamoda/gonkey/v2/checker/addons/openapi2_compliance"
	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/runner"
	aerospikeStorage "github.com/lamoda/gonkey/v2/storage/aerospike"
	mongoStorage "github.com/lamoda/gonkey/v2/storage/mongo"
)

func TestHTTPAndOpenAPICheckers(t *testing.T) {
	schemaChecker := openapiCompliance.NewChecker("openapi.yaml")
	if schemaChecker == nil {
		t.Fatal("load OpenAPI schema")
	}
	server := newServer()
	defer server.Close()

	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   server,
		TestsDir: "cases/http",
		Checkers: []checker.CheckerInterface{schemaChecker},
	})
}

func TestSQLDatabaseChecker(t *testing.T) {
	dsn := os.Getenv("CHECKER_POSTGRES_DSN")
	if dsn == "" {
		dsn = "postgres://gonkey:gonkey@localhost:54330/checker_example?sslmode=disable"
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open PostgreSQL connection: %v", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("connect to PostgreSQL: %v", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS users (id INTEGER PRIMARY KEY, name TEXT NOT NULL)`); err != nil {
		t.Fatalf("create users table: %v", err)
	}
	if _, err := db.ExecContext(ctx, `TRUNCATE users`); err != nil {
		t.Fatalf("clear users table: %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO users (id, name) VALUES (42, 'Ada')`); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	server := newServer()
	defer server.Close()
	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   server,
		TestsDir: "cases/postgres",
		DB:       db,
		DbType:   fixtures.Postgres,
	})
	runner.RunWithMultiDb(t, &runner.RunWithMultiDbParams{
		Server:   server,
		TestsDir: "cases/multidb",
		DbMap: map[string]*runner.DbMapInstance{
			"primary": {DB: db, DbType: fixtures.Postgres},
		},
	})
}

func TestAerospikeChecker(t *testing.T) {
	client, err := aerospikeClient.NewClient("127.0.0.1", 3001)
	if err != nil {
		t.Fatalf("connect to Aerospike: %v", err)
	}
	defer client.Close()

	storage := aerospikeStorage.New(client, "test")
	if err := storage.Truncate("users"); err != nil {
		t.Fatalf("truncate Aerospike set: %v", err)
	}
	if err := storage.InsertBinMap("users", "user-1", map[string]interface{}{"name": "Ada", "active": true}); err != nil {
		t.Fatalf("insert Aerospike record: %v", err)
	}

	server := newServer()
	defer server.Close()
	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   server,
		TestsDir: "cases/aerospike",
		Checkers: []checker.CheckerInterface{aerospikeStorage.NewChecker(storage)},
	})
}

func TestMongoChecker(t *testing.T) {
	uri := os.Getenv("CHECKER_MONGO_URI")
	if uri == "" {
		uri = "mongodb://localhost:27028"
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect to MongoDB: %v", err)
	}
	defer func() {
		if err := client.Disconnect(context.Background()); err != nil {
			t.Errorf("disconnect from MongoDB: %v", err)
		}
	}()
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("ping MongoDB: %v", err)
	}

	collection := client.Database("app").Collection("users")
	if err := collection.Drop(ctx); err != nil {
		t.Fatalf("clear MongoDB collection: %v", err)
	}
	if _, err := collection.InsertOne(ctx, bson.M{"_id": 1, "name": "Ada"}); err != nil {
		t.Fatalf("insert MongoDB document: %v", err)
	}

	server := newServer()
	defer server.Close()
	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   server,
		TestsDir: "cases/mongo",
		Checkers: []checker.CheckerInterface{mongoStorage.NewChecker(mongoStorage.New(client))},
	})
}

func newServer() *httptest.Server {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var (
			status int
			body   string
		)
		switch r.URL.Path {
		case "/health":
			w.Header().Set("X-Health-Status", "ok")
			status, body = http.StatusOK, `{"status":"ok"}`
		case "/users":
			status, body = http.StatusCreated, `{"id":42}`
		case "/records/aerospike/user-1":
			status, body = http.StatusOK, `{"name":"Ada","active":true}`
		case "/records/mongo":
			status, body = http.StatusOK, `{"status":"ok"}`
		default:
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(json.RawMessage(body)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})

	return httptest.NewServer(handler)
}
