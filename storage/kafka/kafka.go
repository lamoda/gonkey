// Package kafka provides the optional Kafka adapter for Gonkey.
package kafka

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"go.yaml.in/yaml/v4"

	"github.com/lamoda/gonkey/v2/models"
)

func kafkaContext(timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout == 0 {
		timeout = 10 * time.Second
	}

	return context.WithTimeout(context.Background(), timeout)
}

type scenario struct {
	Publish []record      `yaml:"publish" json:"publish"`
	Expect  []record      `yaml:"expect" json:"expect"`
	Timeout time.Duration `yaml:"timeout" json:"timeout"`
}

type record struct {
	Topic string  `yaml:"topic" json:"topic"`
	Key   *string `yaml:"key" json:"key"`
	Value string  `yaml:"value" json:"value"`
}

type Adapter struct{ brokers []string }

// New configures the bootstrap brokers for Kafka scenario steps.
func New(brokers ...string) *Adapter { return &Adapter{brokers: slices.Clone(brokers)} }

type attempt struct{ *kgo.Client }

func decodeOptions(options map[string]any) (scenario, error) {
	var s scenario
	data, err := yaml.Dump(options)
	if err != nil {
		return s, err
	}
	err = yaml.Load(data, &s, yaml.WithKnownFields())

	return s, err
}

func (a *Adapter) Prepare(options map[string]any) (models.StorageAttempt, error) {
	scenario, err := decodeOptions(options)
	if err != nil {
		return nil, err
	}
	if len(scenario.Expect)+len(scenario.Publish) == 0 {
		return nil, errors.New("Kafka options require publish or expect")
	}

	if len(a.brokers) == 0 {
		return nil, errors.New("bootstrap brokers are required")
	}
	if scenario.Timeout < 0 {
		return nil, errors.New("timeout must be positive")
	}
	for _, records := range [][]record{scenario.Expect, scenario.Publish} {
		for _, record := range records {
			if record.Topic == "" {
				return nil, errors.New("topic is required")
			}
		}
	}
	client, err := kgo.NewClient(kgo.SeedBrokers(a.brokers...))
	if err != nil {
		return nil, err
	}
	ctx, cancel := kafkaContext(scenario.Timeout)
	defer cancel()
	if err := watchKafkaTopics(ctx, client, scenario.Expect); err != nil {
		client.Close()
		return nil, err
	}
	for _, msg := range scenario.Publish {
		record := &kgo.Record{Topic: msg.Topic, Value: []byte(msg.Value)}
		if msg.Key != nil {
			record.Key = []byte(*msg.Key)
		}
		if err := client.ProduceSync(ctx, record).FirstErr(); err != nil {
			client.Close()
			return nil, fmt.Errorf("publish to %q: %w", msg.Topic, err)
		}
	}

	return attempt{client}, nil
}

func watchKafkaTopics(ctx context.Context, client *kgo.Client, records []record) error {
	offsets := map[string]map[int32]kgo.Offset{}
	for _, rec := range records {
		if offsets[rec.Topic] != nil {
			continue
		}
		meta := kmsg.NewPtrMetadataRequest()
		meta.Topics = []kmsg.MetadataRequestTopic{{Topic: &rec.Topic}}
		resp, err := meta.RequestWith(ctx, client)
		if err != nil {
			return err
		}
		if len(resp.Topics) != 1 {
			return fmt.Errorf("missing metadata for %q", rec.Topic)
		}
		topic := resp.Topics[0]
		if err := kerr.ErrorForCode(topic.ErrorCode); err != nil {
			return fmt.Errorf("topic %q: %w", rec.Topic, err)
		}
		query := kmsg.NewListOffsetsRequestTopic()
		query.Topic = rec.Topic
		for _, p := range topic.Partitions {
			partition := kmsg.NewListOffsetsRequestTopicPartition()
			partition.Partition = p.Partition
			partition.Timestamp = -1
			query.Partitions = append(query.Partitions, partition)
		}
		req := kmsg.NewPtrListOffsetsRequest()
		req.Topics = []kmsg.ListOffsetsRequestTopic{query}
		end, err := req.RequestWith(ctx, client)
		if err != nil {
			return err
		}
		offsets[rec.Topic] = map[int32]kgo.Offset{}
		for _, t := range end.Topics {
			for _, p := range t.Partitions {
				if err := kerr.ErrorForCode(p.ErrorCode); err != nil {
					return fmt.Errorf("offset for %s[%d]: %w", t.Topic, p.Partition, err)
				}
				offsets[rec.Topic][p.Partition] = kgo.NewOffset().At(p.Offset)
			}
		}
		if len(offsets[rec.Topic]) == 0 || len(offsets[rec.Topic]) != len(topic.Partitions) {
			return fmt.Errorf("incomplete offsets for %q", rec.Topic)
		}
	}
	client.AddConsumePartitions(offsets)

	return nil
}

func (a attempt) Expect(options map[string]any) error {
	scenario, err := decodeOptions(options)
	if err != nil {
		return err
	}
	ctx, cancel := kafkaContext(scenario.Timeout)
	defer cancel()
	pending := slices.Clone(scenario.Expect)
	for len(pending) > 0 {
		fetched := a.PollFetches(ctx)
		if errs := fetched.Errors(); len(errs) > 0 {
			return fmt.Errorf("waiting for Kafka value %q on %q: %w", pending[0].Value, pending[0].Topic, errs[0].Err)
		}
		fetched.EachRecord(func(record *kgo.Record) {
			// Prefer a keyed expectation when an unkeyed one also matches.
			match := -1
			for i, m := range pending {
				if record.Topic != m.Topic || string(record.Value) != m.Value {
					continue
				}
				if m.Key == nil {
					match = i
					continue
				}
				if record.Key != nil && string(record.Key) == *m.Key {
					match = i
					break
				}
			}
			if match >= 0 {
				pending = slices.Delete(pending, match, match+1)
			}
		})
	}

	return nil
}
