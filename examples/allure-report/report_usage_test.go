package allure_report

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lamoda/gonkey/v2"
)

// Example of using gonkey as a library with Allure 2 reports

func TestAPIWithAllure2(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/api/users" && r.Method == "POST" {
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id": 123, "username": "newuser", "email": "user@example.com"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv("GONKEY_ALLURE_DIR", "./allure-results")
	t.Setenv("GONKEY_ALLURE_FORMAT", "v2")

	gonkey.RunTests(t, srv.URL, "./simple_api_test.yaml",
		gonkey.WithAllureLabels(
			gonkey.AllureLabel{Name: "package", Value: "api"},
			gonkey.AllureLabel{Name: "testClass", Value: "UsersHandler"},
		),
	)
}

func TestAPIWithAllure1Legacy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/api/users" && r.Method == "POST" {
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id": 123, "username": "newuser", "email": "user@example.com"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv("GONKEY_ALLURE_DIR", "./allure-results-v1")
	t.Setenv("GONKEY_ALLURE_FORMAT", "v1")

	gonkey.RunTests(t, srv.URL, "./simple_api_test.yaml")
}

func TestAPIWithAllure2Default(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/api/users" && r.Method == "POST" {
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id": 123, "username": "newuser", "email": "user@example.com"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv("GONKEY_ALLURE_DIR", "./allure-results-default")
	t.Setenv("GONKEY_ALLURE_FORMAT", "")

	gonkey.RunTests(t, srv.URL, "./simple_api_test.yaml")
}

func TestAPIWithoutAllure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/api/users" && r.Method == "POST" {
			w.WriteHeader(http.StatusCreated)
			w.Write([]byte(`{"id": 123, "username": "newuser", "email": "user@example.com"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv("GONKEY_ALLURE_DIR", "")
	t.Setenv("GONKEY_ALLURE_FORMAT", "")

	gonkey.RunTests(t, srv.URL, "./simple_api_test.yaml")
}

func TestAPIWithAllure2_TestITLabels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/api/users/123" && r.Method == "GET" {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"id": 123, "username": "testuser", "email": "test@example.com"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv("GONKEY_ALLURE_DIR", "./allure-results-without-labels")
	t.Setenv("GONKEY_ALLURE_FORMAT", "v2")

	gonkey.RunTests(t, srv.URL, "without_labels_test.yaml",
		gonkey.WithAllureLabels(
			gonkey.AllureLabel{Name: "package", Value: "api"},
			gonkey.AllureLabel{Name: "testClass", Value: "UsersHandler"},
		),
	)
}

func TestAPIWithAllure2_CustomDefaultLabels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/api/users/123" && r.Method == "GET" {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`{"id": 123, "username": "testuser", "email": "test@example.com"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	t.Setenv("GONKEY_ALLURE_DIR", "./allure-results-custom-labels")
	t.Setenv("GONKEY_ALLURE_FORMAT", "v2")

	gonkey.RunTests(t, srv.URL, "without_labels_test.yaml",
		gonkey.WithAllureLabels(
			gonkey.AllureLabel{Name: "layer", Value: "Integration"},
			gonkey.AllureLabel{Name: "package", Value: "cron"},
			gonkey.AllureLabel{Name: "package", Value: "api"},
			gonkey.AllureLabel{Name: "testClass", Value: "UsersHandler"},
		),
	)
}
