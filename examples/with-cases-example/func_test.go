package main

import (
	"net/http/httptest"
	"os"
	"testing"

	"github.com/lamoda/gonkey/v2/mocks"
	"github.com/lamoda/gonkey/v2/runner"
)

func TestProxy(t *testing.T) {
	m := mocks.NewNop("backend")
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	defer m.Shutdown()

	os.Setenv("BACKEND_ADDR", m.Service("backend").ServerAddr())
	initServer()
	srv := httptest.NewServer(nil)

	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:   srv,
		TestsDir: "cases",
		Mocks:    m,
	})
}
