package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/runner"
	mongoStorage "github.com/lamoda/gonkey/v2/storage/mongo"
)

func openMongo(t *testing.T) *mongo.Client {
	t.Helper()
	uri := storageEnv(t, "GONKEY_TEST_MONGO_URI")

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatalf("connect to MongoDB: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.Disconnect(ctx); err != nil {
			t.Errorf("disconnect from MongoDB: %v", err)
		}
	})

	if err := client.Ping(ctx, nil); err != nil {
		t.Fatalf("ping MongoDB: %v", err)
	}

	return client
}

func TestMongoFixtureLoader(t *testing.T) {
	client := openMongo(t)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cursor, err := client.Database("app").Collection("users").Find(r.Context(), bson.D{}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer cursor.Close(r.Context())

		users := make([]bson.M, 0)
		if err := cursor.All(r.Context(), &users); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(bson.M{"users": users}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	})

	server := httptest.NewServer(handler)
	defer server.Close()

	storage := mongoStorage.New(client)
	loader := mongoStorage.NewLoader(storage, "fixtures/mongo", false)
	mongoChecker := mongoStorage.NewChecker(storage)

	runner.RunWithTesting(t, &runner.RunWithTestingParams{
		Server:        server,
		TestsDir:      "cases/mongo",
		FixtureLoader: loader,
		Checkers: []checker.CheckerInterface{
			mongoChecker,
		},
	})
}
