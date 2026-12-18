package redis

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"

	"github.com/lamoda/gonkey/v2/internal/redisfixture"
)

type Loader struct {
	locations []string
	options   redis.Options
}

type LoaderOptions struct {
	FixtureDir string
	Redis      *redis.Options
}

func New(opts LoaderOptions) *Loader {
	return &Loader{
		locations: []string{opts.FixtureDir},
		options:   *opts.Redis,
	}
}

func (l *Loader) Load(names []string) error {
	ctx := redisfixture.NewContext()
	fileParser := redisfixture.New(l.locations)
	fixtureList, err := fileParser.ParseFiles(ctx, names)
	if err != nil {
		return err
	}

	return l.loadData(fixtureList)
}

func (l *Loader) loadKeys(ctx context.Context, pipe redis.Pipeliner, db redisfixture.Database) error {
	if db.Keys == nil {
		return nil
	}
	for k, v := range db.Keys.Values {
		if err := pipe.Set(ctx, k, v.Value.Value, v.Expiration).Err(); err != nil {
			return err
		}
	}

	return nil
}

func (l *Loader) loadSets(ctx context.Context, pipe redis.Pipeliner, db redisfixture.Database) error {
	if db.Sets == nil {
		return nil
	}
	for setKey, setRecord := range db.Sets.Values {
		values := make([]any, 0, len(setRecord.Values))
		for _, v := range setRecord.Values {
			values = append(values, v.Value.Value)
		}
		if err := pipe.SAdd(ctx, setKey, values).Err(); err != nil {
			return err
		}
		if setRecord.Expiration > 0 {
			if err := pipe.Expire(ctx, setKey, setRecord.Expiration).Err(); err != nil {
				return err
			}
		}
	}

	return nil
}

func (l *Loader) loadHashes(ctx context.Context, pipe redis.Pipeliner, db redisfixture.Database) error {
	if db.Hashes == nil {
		return nil
	}
	for key, record := range db.Hashes.Values {
		values := make([]any, 0, len(record.Values)*2)
		for _, v := range record.Values {
			values = append(values, v.Key.Value, v.Value.Value)
		}
		if err := pipe.HSet(ctx, key, values...).Err(); err != nil {
			return err
		}
		if record.Expiration > 0 {
			if err := pipe.Expire(ctx, key, record.Expiration).Err(); err != nil {
				return err
			}
		}
	}

	return nil
}

func (l *Loader) loadLists(ctx context.Context, pipe redis.Pipeliner, db redisfixture.Database) error {
	if db.Lists == nil {
		return nil
	}
	for key, record := range db.Lists.Values {
		values := make([]any, 0, len(record.Values))
		for _, v := range record.Values {
			values = append(values, v.Value.Value)
		}
		if err := pipe.RPush(ctx, key, values...).Err(); err != nil {
			return err
		}
		if record.Expiration > 0 {
			if err := pipe.Expire(ctx, key, record.Expiration).Err(); err != nil {
				return err
			}
		}
	}

	return nil
}

func (l *Loader) loadSortedSets(ctx context.Context, pipe redis.Pipeliner, db redisfixture.Database) error {
	if db.ZSets == nil {
		return nil
	}
	for key, record := range db.ZSets.Values {
		values := make([]redis.Z, 0, len(record.Values))
		for _, v := range record.Values {
			values = append(values, redis.Z{
				Score:  v.Score,
				Member: v.Value.Value,
			})
		}
		if err := pipe.ZAdd(ctx, key, values...).Err(); err != nil {
			return err
		}
		if record.Expiration > 0 {
			if err := pipe.Expire(ctx, key, record.Expiration).Err(); err != nil {
				return err
			}
		}
	}

	return nil
}

func (l *Loader) loadRedisDatabase(ctx context.Context, client *redis.Client, db redisfixture.Database) error {
	pipe := client.Pipeline()

	if err := l.loadKeys(ctx, pipe, db); err != nil {
		return err
	}

	if err := l.loadSets(ctx, pipe, db); err != nil {
		return err
	}

	if err := l.loadHashes(ctx, pipe, db); err != nil {
		return err
	}

	if err := l.loadLists(ctx, pipe, db); err != nil {
		return err
	}

	if err := l.loadSortedSets(ctx, pipe, db); err != nil {
		return err
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}

	return nil
}

func (l *Loader) loadData(fixtures []*redisfixture.Fixture) error {
	ctx := context.Background()
	clients := make(map[int]*redis.Client)
	defer func() {
		for _, client := range clients {
			_ = client.Close()
		}
	}()

	for _, fixture := range fixtures {
		for dbID, db := range fixture.Databases {
			if dbID < 0 {
				return fmt.Errorf("invalid Redis database number %d", dbID)
			}
			client := clients[dbID]
			if client == nil {
				options := l.options
				options.DB = dbID
				client = redis.NewClient(&options)
				clients[dbID] = client
				if err := client.FlushDB(ctx).Err(); err != nil {
					return fmt.Errorf("flush Redis database %d: %w", dbID, err)
				}
			}
			if err := l.loadRedisDatabase(ctx, client, db); err != nil {
				return fmt.Errorf("load Redis database %d: %w", dbID, err)
			}
		}
	}

	return nil
}
