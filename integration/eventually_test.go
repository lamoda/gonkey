package integration_test

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/fixtures"
)

func TestEventuallyPostgres(t *testing.T) {
	db := openPostgres(t)
	if _, err := db.Exec("DELETE FROM users WHERE id = 89123"); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	var workers sync.WaitGroup
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		workers.Go(func() {
			for _, query := range []string{"INSERT INTO users VALUES (89123,'pending')", "UPDATE users SET name='processed' WHERE id=89123"} {
				time.Sleep(40 * time.Millisecond)
				if _, err := db.Exec(query); err != nil {
					t.Error(err)
					return
				}
			}
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("{}"))
	}))
	defer workers.Wait()
	defer server.Close()
	gonkey.RunTests(t, server.URL, "cases/eventually", gonkey.WithSQL("postgres", db, fixtures.Postgres, ""))
	if calls.Load() != 1 {
		t.Fatalf("received %d requests", calls.Load())
	}
}
