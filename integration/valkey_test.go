package integration_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/redis/go-redis/v9"
	"github.com/valkey-io/valkey-go"

	"github.com/lamoda/gonkey/v2/runner"
	valkeyStorage "github.com/lamoda/gonkey/v2/storage/valkey"
)

func TestValkeyFixtureLoader(t *testing.T) {
	addr := storageEnv(t, "GONKEY_TEST_VALKEY_ADDR")
	client := redis.NewClient(&redis.Options{Addr: addr, DB: 1})
	defer client.Close()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, err := client.Get(r.Context(), "user:1").Result()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		_, _ = w.Write([]byte(name))
	}))
	defer server.Close()

	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   server,
		TestsDir: "cases/valkey",
		FixtureLoader: valkeyStorage.New(valkeyStorage.LoaderOptions{
			FixtureDir: "fixtures/valkey",
			Valkey:     valkey.ClientOption{InitAddress: []string{addr}},
		}),
	})
}
