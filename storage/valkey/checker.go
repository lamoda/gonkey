package valkey

import (
	"context"

	"github.com/valkey-io/valkey-go"

	"github.com/lamoda/gonkey/v2/checker"
	"github.com/lamoda/gonkey/v2/checker/response_db"
)

// NewChecker checks string keys using GET on the client's selected database.
func NewChecker(client valkey.Client) checker.CheckerInterface {
	return response_db.NewKeyValueChecker(func(ctx context.Context, key string) (string, error) {
		return client.Do(ctx, client.B().Get().Key(key).Build()).ToString()
	}, valkey.Nil)
}
