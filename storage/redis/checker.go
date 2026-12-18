package redis

import (
	"context"

	"github.com/redis/go-redis/v9"

	"github.com/lamoda/gonkey/v2"
)

// NewChecker checks string keys using GET on the client's selected database.
func NewChecker(client redis.Cmdable) gonkey.Checker {
	return gonkey.NewKeyValueChecker(func(ctx context.Context, key string) (string, error) {
		return client.Get(ctx, key).Result()
	}, redis.Nil)
}
