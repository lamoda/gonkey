package valkey

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/valkey-io/valkey-go"

	"github.com/lamoda/gonkey/v2/internal/redisfixture"
)

type Loader struct {
	locations []string
	options   valkey.ClientOption
}

type LoaderOptions struct {
	FixtureDir string
	Valkey     valkey.ClientOption
}

func New(opts LoaderOptions) *Loader {
	return &Loader{
		locations: []string{opts.FixtureDir},
		options:   opts.Valkey,
	}
}

func (l *Loader) Load(names []string) error {
	fileParser := redisfixture.New(l.locations)
	fixtures, err := fileParser.ParseFiles(redisfixture.NewContext(), names)
	if err != nil {
		return err
	}

	ctx := context.Background()
	clients := make(map[int]valkey.Client)
	defer func() {
		for _, client := range clients {
			client.Close()
		}
	}()

	for _, fixture := range fixtures {
		for dbID, db := range fixture.Databases {
			if dbID < 0 {
				return fmt.Errorf("invalid Valkey database number %d", dbID)
			}
			client := clients[dbID]
			if client == nil {
				options := l.options
				options.SelectDB = dbID
				options.ForceSingleClient = true
				client, err = valkey.NewClient(options)
				if client != nil {
					clients[dbID] = client
				}
				if err != nil {
					return fmt.Errorf("connect to Valkey database %d: %w", dbID, err)
				}
				if err := client.Do(ctx, client.B().Flushdb().Build()).Error(); err != nil {
					return fmt.Errorf("flush Valkey database %d: %w", dbID, err)
				}
			}
			if err := loadDatabase(ctx, client, db); err != nil {
				return fmt.Errorf("load Valkey database %d: %w", dbID, err)
			}
		}
	}

	return nil
}

func loadDatabase(ctx context.Context, client valkey.Client, db redisfixture.Database) error {
	b := client.B()
	var commands []valkey.Completed

	expire := func(key string, ttl time.Duration) {
		if ttl > 0 {
			commands = append(commands, b.Pexpire().Key(key).Milliseconds(max(1, ttl.Milliseconds())).Build())
		}
	}

	if db.Keys != nil {
		for key, record := range db.Keys.Values {
			set := b.Set().Key(key).Value(encodeValue(record.Value))
			switch {
			case record.Expiration == -1: // go-redis KeepTTL
				commands = append(commands, set.Keepttl().Build())
			case record.Expiration > 0:
				commands = append(commands, set.PxMilliseconds(max(1, record.Expiration.Milliseconds())).Build())
			default:
				commands = append(commands, set.Build())
			}
		}
	}
	if db.Sets != nil {
		for key, record := range db.Sets.Values {
			members := make([]string, 0, len(record.Values))
			for _, v := range record.Values {
				members = append(members, encodeValue(v.Value))
			}
			commands = append(commands, b.Sadd().Key(key).Member(members...).Build())
			expire(key, record.Expiration)
		}
	}
	if db.Hashes != nil {
		for key, record := range db.Hashes.Values {
			hash := b.Hset().Key(key).FieldValue()
			for _, v := range record.Values {
				hash = hash.FieldValue(encodeValue(v.Key), encodeValue(v.Value))
			}
			commands = append(commands, hash.Build())
			expire(key, record.Expiration)
		}
	}
	if db.Lists != nil {
		for key, record := range db.Lists.Values {
			elements := make([]string, 0, len(record.Values))
			for _, v := range record.Values {
				elements = append(elements, encodeValue(v.Value))
			}
			commands = append(commands, b.Rpush().Key(key).Element(elements...).Build())
			expire(key, record.Expiration)
		}
	}
	if db.ZSets != nil {
		for key, record := range db.ZSets.Values {
			sortedSet := b.Zadd().Key(key).ScoreMember()
			for _, v := range record.Values {
				sortedSet = sortedSet.ScoreMember(v.Score, encodeValue(v.Value))
			}
			commands = append(commands, sortedSet.Build())
			expire(key, record.Expiration)
		}
	}

	for _, result := range client.DoMulti(ctx, commands...) {
		if err := result.Error(); err != nil {
			return err
		}
	}

	return nil
}

func encodeValue(v redisfixture.Value) string {
	if value, ok := v.Value.(float64); ok {
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	if v.Value == nil {
		return ""
	}

	return fmt.Sprint(v.Value)
}
