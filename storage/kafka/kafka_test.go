package kafka

import (
	"context"
	"errors"
	"testing"

	"github.com/twmb/franz-go/pkg/kfake"
)

func TestKafkaExpectationSkipsEarlierRecords(t *testing.T) {
	cluster := kfake.MustCluster(kfake.SeedTopics(2, "events"))
	defer cluster.Close()
	records := []map[string]string{{"topic": "events", "value": "old"}}
	producer, err := New(cluster.ListenAddrs()...).Prepare(map[string]any{"publish": records})
	if err != nil {
		t.Fatal(err)
	}
	producer.Close()
	scenario := map[string]any{"expect": records}
	consumer, err := New(cluster.ListenAddrs()...).Prepare(scenario)
	if err != nil {
		t.Fatal(err)
	}
	defer consumer.Close()
	scenario["timeout"] = "250ms"
	if err := consumer.Expect(scenario); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected timeout waiting for fresh event, got %v", err)
	}
}
