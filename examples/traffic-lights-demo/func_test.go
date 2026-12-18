package main

import (
	"net/http/httptest"
	"testing"

	"github.com/lamoda/gonkey/v2"
)

func Test_API(t *testing.T) {
	initServer()

	srv := httptest.NewServer(nil)
	t.Cleanup(srv.Close)

	gonkey.RunTests(t, srv.URL, "tests/cases")
}
