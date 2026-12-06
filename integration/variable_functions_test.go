package integration_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/lamoda/gonkey/v2/runner"
)

func TestVariableFunctions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if requestID := r.Header.Get("X-Request-Id"); requestID != "" {
			w.Header().Set("X-Request-Id", requestID)
		}
		_, _ = io.Copy(w, r.Body)
	}))
	t.Cleanup(server.Close)

	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   server,
		TestsDir: "cases/variable-functions",
		VariableFunctions: map[string]runner.VariableFunction{
			"generateUUID4": func() (string, error) {
				return uuid.NewV4().String(), nil
			},
			"unixTimestamp": func() (string, error) {
				return strconv.FormatInt(time.Now().Unix(), 10), nil
			},
		},
	})
}
