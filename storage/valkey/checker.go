package valkey

import (
	"context"

	"github.com/valkey-io/valkey-go"

	"github.com/lamoda/gonkey/v2"
)

// NewChecker checks string keys using GET on the client's selected database.
func NewChecker(client valkey.Client) gonkey.Checker {
	return gonkey.NewKeyValueChecker(func(ctx context.Context, key string) (string, error) {
		return client.Do(ctx, client.B().Get().Key(key).Build()).ToString()
	}, valkey.Nil)
}
