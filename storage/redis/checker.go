package redis

import (
	"context"

	"github.com/redis/go-redis/v9"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
)

// NewChecker checks string keys using GET on the client's selected database.
func NewChecker(client redis.Cmdable) checker.CheckerInterface {
	return response_db.NewKeyValueChecker(func(ctx context.Context, key string) (string, error) {
		return client.Get(ctx, key).Result()
	}, redis.Nil)
}
