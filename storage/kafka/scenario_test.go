package kafka_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kfake"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/lamoda/gonkey/v2"
	"github.com/lamoda/gonkey/v2/storage/kafka"
)

func TestKafkaScenario(t *testing.T) {
	cluster := kfake.MustCluster(kfake.SeedTopics(3, "input", "output"))
	defer cluster.Close()
	service, err := kgo.NewClient(kgo.SeedBrokers(cluster.ListenAddrs()...), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{"input": {0: kgo.NewOffset().AtStart(), 1: kgo.NewOffset().AtStart(), 2: kgo.NewOffset().AtStart()}}))
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		batch := service.PollRecords(ctx, 1)
		if len(batch.Errors()) > 0 || len(batch.Records()) != 1 {
			http.Error(w, "missing input", http.StatusInternalServerError)
			return
		}
		input := batch.Records()[0]
		if string(input.Key) != "order-42" {
			http.Error(w, "unexpected order key", http.StatusInternalServerError)
			return
		}
		err := service.ProduceSync(ctx, &kgo.Record{Topic: "output", Key: input.Key, Value: append(input.Value, []byte("-done")...)}).FirstErr()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "case.yaml")
	err = os.WriteFile(path, []byte(`- name: process Kafka input
  method: POST
  path: /run
  variables:
    id: order-42
  dbChecks:
    - dbName: kafka
      options:
        timeout: 5s
        publish:
          - {topic: input, key: "{{$id}}", value: work}
        expect:
          - {topic: output, key: "{{$id}}", value: work-done}
  response:
    204: ""
`), 0600)
	if err != nil {
		t.Fatal(err)
	}
	gonkey.RunTests(t, server.URL, path, gonkey.WithStorage("kafka", gonkey.Storage{Preparer: kafka.New(cluster.ListenAddrs()...)}))
}
