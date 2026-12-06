module github.com/lamoda/gonkey/v2/cmd/gonkey

go 1.27

require (
	github.com/aerospike/aerospike-client-go/v5 v5.11.0
	github.com/joho/godotenv v1.5.1
	github.com/lamoda/gonkey/v2 v2.0.0
	github.com/lamoda/gonkey/v2/storage/aerospike v1.0.0
	github.com/lamoda/gonkey/v2/storage/redis v1.0.0
	github.com/lamoda/gonkey/v2/storage/valkey v1.0.0
	github.com/lib/pq v1.12.3
	github.com/redis/go-redis/v9 v9.24.1
	github.com/valkey-io/valkey-go v1.0.80
)

require (
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/yuin/gopher-lua v1.1.2 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)
