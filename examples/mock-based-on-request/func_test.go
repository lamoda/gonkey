package main

import (
	"net/http/httptest"
	"os"
	"testing"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/mocks"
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

	gonkey.RunTests(t, srv.URL, "cases",
		gonkey.WithMocks(m),
	)
}
