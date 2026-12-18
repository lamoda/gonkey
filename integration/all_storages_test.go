package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	aerospikeClient "github.com/aerospike/aerospike-client-go/v5"
	redisClient "github.com/redis/go-redis/v9"
	valkeyClient "github.com/valkey-io/valkey-go"
	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/fixtures"
	aerospikeStorage "github.com/lamoda/gonkey/v2/storage/aerospike"
	mongoStorage "github.com/lamoda/gonkey/v2/storage/mongo"
	pgxStorage "github.com/lamoda/gonkey/v2/storage/pgx"
	redisStorage "github.com/lamoda/gonkey/v2/storage/redis"
	valkeyStorage "github.com/lamoda/gonkey/v2/storage/valkey"
)

func TestAllStorageFixtures(t *testing.T) {
	const fixtureDir = "fixtures/all-storages"
	const key = "all-storages"

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	postgres := openPostgres(t)
	pgx := openPGX(t, ctx)
	mysql := openMySQL(t)
	mongo := openMongo(t)
	aerospike := openAerospike(t)
	aerospikeKey, keyErr := aerospikeClient.NewKey("test", "users", key)
	if keyErr != nil {
		t.Fatal(keyErr)
	}

	redisAddr := storageEnv(t, "GONKEY_TEST_REDIS_ADDR")
	redis := redisClient.NewClient(&redisClient.Options{Addr: redisAddr, DB: 3})
	defer redis.Close()

	valkeyAddr := storageEnv(t, "GONKEY_TEST_VALKEY_ADDR")
	valkey, err := valkeyClient.NewClient(valkeyClient.ClientOption{
		InitAddress:       []string{valkeyAddr},
		SelectDB:          3,
		ForceSingleClient: true,
	})
	if valkey != nil {
		defer valkey.Close()
	}
	if err != nil {
		t.Fatal(err)
	}

	readers := map[string]func(context.Context) (any, error){
		"postgres": func(ctx context.Context) (any, error) {
			var name string
			err := postgres.QueryRowContext(ctx, "SELECT name FROM users WHERE id = 314").Scan(&name)
			return name, err
		},
		"pgx": func(ctx context.Context) (any, error) {
			var name string
			err := pgx.QueryRow(ctx, "SELECT name FROM pgx_users WHERE id = 314").Scan(&name)
			return name, err
		},
		"mysql": func(ctx context.Context) (any, error) {
			var note string
			err := mysql.QueryRowContext(ctx, "SELECT note FROM my_table WHERE my_field = ?", key).Scan(&note)
			return note, err
		},
		"mongo": func(ctx context.Context) (any, error) {
			var user struct {
				Name string `bson:"name"`
			}
			err := mongo.Database("app").Collection("users").FindOne(ctx, bson.M{"_id": 314}).Decode(&user)
			return user.Name, err
		},
		"aerospike": func(_ context.Context) (any, error) {
			record, err := aerospike.Get(nil, aerospikeKey, "name")
			if err != nil {
				return nil, err
			}
			return record.Bins["name"], nil
		},
		"redis": func(ctx context.Context) (any, error) {
			return redis.Get(ctx, key).Result()
		},
		"valkey": func(ctx context.Context) (any, error) {
			return valkey.Do(ctx, valkey.B().Get().Key(key).Build()).ToString()
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/records" {
			http.NotFound(w, r)
			return
		}
		records := make(map[string]any, len(readers))
		for name, read := range readers {
			value, err := read(r.Context())
			if err != nil {
				http.Error(w, name+": "+err.Error(), http.StatusInternalServerError)
				return
			}
			records[name] = value
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(records); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	defer server.Close()

	gonkey.RunTests(t, server.URL, "cases/all-storages",
		gonkey.WithDefaultStorage("postgres"),
		gonkey.WithSQL("postgres", postgres, fixtures.Postgres, fixtureDir),
		gonkey.WithSQL("mysql", mysql, fixtures.Mysql, fixtureDir),
		gonkey.WithStorage("pgx", gonkey.Storage{
			Fixtures: pgxStorage.NewLoader(ctx, pgx, fixtureDir, false),
			Checker:  pgxStorage.NewChecker(ctx, pgx),
		}),
		gonkey.WithStorage("mongo", gonkey.Storage{
			Fixtures: mongoStorage.NewLoader(mongoStorage.New(mongo), fixtureDir, false),
			Checker:  mongoStorage.NewChecker(mongoStorage.New(mongo)),
		}),
		gonkey.WithStorage("aerospike", gonkey.Storage{
			Fixtures: aerospikeStorage.NewLoader(aerospikeStorage.New(aerospike, "test"), fixtureDir, false),
			Checker:  aerospikeStorage.NewChecker(aerospikeStorage.New(aerospike, "test")),
		}),
		gonkey.WithStorage("redis", gonkey.Storage{
			Checker: redisStorage.NewChecker(redis),
			Fixtures: redisStorage.New(redisStorage.LoaderOptions{
				FixtureDir: fixtureDir,
				Redis:      &redisClient.Options{Addr: redisAddr},
			}),
		}),
		gonkey.WithStorage("valkey", gonkey.Storage{
			Checker: valkeyStorage.NewChecker(valkey),
			Fixtures: valkeyStorage.New(valkeyStorage.LoaderOptions{
				FixtureDir: fixtureDir,
				Valkey:     valkeyClient.ClientOption{InitAddress: []string{valkeyAddr}},
			}),
		}),
	)
}
