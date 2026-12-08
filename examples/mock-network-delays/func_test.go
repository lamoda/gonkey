package mocknetworkdelays

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/lamoda/gonkey/v2/internal/testutils"
	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/runner"
)

func TestMockNetworkDelays(t *testing.T) {
	m := mocks.NewNop("backend")
	testutils.Require(t).NoError(m.Start())
	defer m.Shutdown()

	client := &http.Client{Timeout: 250 * time.Millisecond}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError := func(err error, phase string) {
			if errors.Is(err, context.DeadlineExceeded) {
				http.Error(w, "upstream "+phase+" timeout", http.StatusGatewayTimeout)
				return
			}
			http.Error(w, err.Error(), http.StatusBadGateway)
		}

		request, err := http.NewRequestWithContext(r.Context(), http.MethodGet, "http://"+os.Getenv("GONKEY_MOCK_BACKEND"), nil)
		if err != nil {
			writeError(err, "request")
			return
		}
		response, err := client.Do(request)
		if err != nil {
			writeError(err, "headers")
			return
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil {
			writeError(err, "body")
			return
		}
		w.WriteHeader(response.StatusCode)
		w.Write(body)
	}))
	defer server.Close()

	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   server,
		TestsDir: "cases",
		Mocks:    m,
	})
}
