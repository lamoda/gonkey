package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/storage/kafka"
)

func TestKafkaPublishAndExpect(t *testing.T) {
	addr := storageEnv(t, "GONKEY_TEST_KAFKA_ADDR")
	prefix := "gonkey-" + uuid.NewString()
	input, output := prefix+"-input", prefix+"-output"
	t.Setenv("GONKEY_KAFKA_INPUT", input)
	t.Setenv("GONKEY_KAFKA_OUTPUT", output)

	client, err := kgo.NewClient(kgo.SeedBrokers(addr), kgo.ConsumeTopics(input), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	admin := kadm.NewClient(client)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		results, err := admin.DeleteTopics(ctx, input, output)
		if err == nil {
			err = results.Error()
		}
		if err != nil {
			t.Errorf("delete test topics: %v", err)
		}
	}()
	topics, err := admin.CreateTopics(ctx, 3, 1, nil, input, output)
	if err != nil {
		t.Fatal(err)
	}
	if err := topics.Error(); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		fetched := client.PollRecords(ctx, 1)
		if err := fetched.Err(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		records := fetched.Records()
		if len(records) != 1 || string(records[0].Key) != "order-42" || string(records[0].Value) != `{"state":"pending"}` {
			http.Error(w, "unexpected Kafka input", http.StatusBadRequest)
			return
		}
		reply := &kgo.Record{Topic: output, Key: records[0].Key, Value: []byte(`{"state":"processed"}`)}
		if err := client.ProduceSync(ctx, reply).FirstErr(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	gonkey.RunTests(t, server.URL, "cases/kafka", gonkey.WithStorage("kafka", gonkey.Storage{Preparer: kafka.New(addr)}))
}
