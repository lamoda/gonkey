package integration_test

import (
	"reflect"
	"testing"

	redisClient "github.com/redis/go-redis/v9"
	valkeyClient "github.com/valkey-io/valkey-go"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/fixtures"
	redisStorage "github.com/lamoda/gonkey/v2/storage/redis"
	valkeyStorage "github.com/lamoda/gonkey/v2/storage/valkey"
)

func TestKeyValueFixtures(t *testing.T) {
	const fixtureDir = "fixtures/key-value"

	t.Run("Redis", func(t *testing.T) {
		addr := storageEnv(t, "GONKEY_TEST_REDIS_ADDR")
		options := &redisClient.Options{Addr: addr}
		loader := redisStorage.New(redisStorage.LoaderOptions{FixtureDir: fixtureDir, Redis: options})
		checkKeyValueFixtures(t, options, loader)
	})

	t.Run("Valkey", func(t *testing.T) {
		addr := storageEnv(t, "GONKEY_TEST_VALKEY_ADDR")
		loader := valkeyStorage.New(valkeyStorage.LoaderOptions{
			FixtureDir: fixtureDir,
			Valkey:     valkeyClient.ClientOption{InitAddress: []string{addr}},
		})
		checkKeyValueFixtures(t, &redisClient.Options{Addr: addr}, loader)
	})
}

func checkKeyValueFixtures(t *testing.T, options *redisClient.Options, loader fixtures.Loader) {
	t.Helper()

	client := func(db int) *redisClient.Client {
		dbOptions := *options
		dbOptions.DB = db
		client := redisClient.NewClient(&dbOptions)
		t.Cleanup(func() { _ = client.Close() })
		if err := client.Set(t.Context(), "stale", "old", 0).Err(); err != nil {
			t.Fatal(err)
		}
		return client
	}
	db0, db1, db2 := client(0), client(1), client(2)
	server := newServer()
	defer server.Close()
	gonkey.RunTests(t, server.URL, "cases/key-value",
		gonkey.WithStorage("cache", gonkey.Storage{Fixtures: loader}),
		gonkey.WithDefaultStorage("cache"),
	)

	ctx := t.Context()
	assertValue(t, db0.Get(ctx, "stale"), "old")
	assertValue(t, db1.Exists(ctx, "stale"), int64(0))
	assertValue(t, db2.Exists(ctx, "stale"), int64(0))
	assertValue(t, db1.Get(ctx, "shared"), "first")
	assertValue(t, db2.Get(ctx, "shared"), "second")
	assertValue(t, db1.Get(ctx, "extra"), "additional fixture")
	assertValue(t, db1.SIsMember(ctx, "numbers", "2.5"), true)
	assertValue(t, db1.SCard(ctx, "numbers"), int64(2))
	assertValue(t, db1.HGetAll(ctx, "profile"), map[string]string{"name": "Ada"})
	assertValue(t, db1.LRange(ctx, "queue", 0, -1), []string{"2", "1"})
	assertValue(t, db1.ZScore(ctx, "ranking", "Ada"), 1.5)
	if ttl, err := db1.TTL(ctx, "shared").Result(); err != nil || ttl <= 0 {
		t.Fatalf("expected expiration on shared, got %s, error %v", ttl, err)
	}
}

func assertValue[T any](t *testing.T, cmd interface{ Result() (T, error) }, want T) {
	t.Helper()
	got, err := cmd.Result()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
