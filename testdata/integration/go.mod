module github.com/lamoda/gonkey/v2/integration

go 1.27

require (
	github.com/ClickHouse/clickhouse-go/v2 v2.52.0
	github.com/aerospike/aerospike-client-go/v5 v5.11.0
	github.com/go-sql-driver/mysql v1.11.0
	github.com/google/uuid v1.6.0
	github.com/jackc/pgx/v5 v5.13.0
	github.com/lamoda/gonkey/v2 v2.0.0
	github.com/lamoda/gonkey/v2/checker/addons/openapi2_compliance v0.0.0
	github.com/lamoda/gonkey/v2/storage/aerospike v1.0.0
	github.com/lamoda/gonkey/v2/storage/clickhouse v1.0.0
	github.com/lamoda/gonkey/v2/storage/kafka v1.0.0
	github.com/lamoda/gonkey/v2/storage/mongo v1.0.0
	github.com/lamoda/gonkey/v2/storage/pgx v0.0.0
	github.com/lamoda/gonkey/v2/storage/redis v1.0.0
	github.com/lamoda/gonkey/v2/storage/valkey v1.0.0
	github.com/lib/pq v1.12.3
	github.com/redis/go-redis/v9 v9.24.1
	github.com/twmb/franz-go v1.22.4
	github.com/twmb/franz-go/pkg/kadm v1.20.1
	github.com/valkey-io/valkey-go v1.0.80
	go.mongodb.org/mongo-driver/v2 v2.11.0
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/ClickHouse/ch-go v0.76.0 // indirect
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-faster/city v1.0.1 // indirect
	github.com/go-faster/errors v0.8.0 // indirect
	github.com/go-openapi/analysis v1.0.3 // indirect
	github.com/go-openapi/core/json v0.0.5 // indirect
	github.com/go-openapi/errors v0.22.9 // indirect
	github.com/go-openapi/go-yaml v0.0.6 // indirect
	github.com/go-openapi/jsonpointer v1.0.4 // indirect
	github.com/go-openapi/jsonreference v1.0.4 // indirect
	github.com/go-openapi/loads v0.26.0 // indirect
	github.com/go-openapi/spec v1.0.3 // indirect
	github.com/go-openapi/strfmt v0.28.0 // indirect
	github.com/go-openapi/swag/conv v0.30.0 // indirect
	github.com/go-openapi/swag/fileutils v0.30.0 // indirect
	github.com/go-openapi/swag/jsonutils v0.30.0 // indirect
	github.com/go-openapi/swag/loading v0.30.0 // indirect
	github.com/go-openapi/swag/mangling v0.30.0 // indirect
	github.com/go-openapi/swag/pools v0.30.0 // indirect
	github.com/go-openapi/swag/stringutils v0.30.0 // indirect
	github.com/go-openapi/swag/typeutils v0.30.0 // indirect
	github.com/go-openapi/swag/yamlutils v0.30.0 // indirect
	github.com/go-openapi/validate v1.0.5 // indirect
	github.com/go-viper/mapstructure/v2 v2.5.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.4 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/oklog/ulid/v2 v2.1.2 // indirect
	github.com/paulmach/orb v0.14.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.35 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/shopspring/decimal v1.6.0 // indirect
	github.com/twmb/franz-go/pkg/kmsg v1.15.3 // indirect
	github.com/xdg-go/scram v1.4.1 // indirect
	github.com/xdg-go/stringprep v1.0.5 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	github.com/yuin/gopher-lua v1.1.2 // indirect
	go.opentelemetry.io/otel v1.48.0 // indirect
	go.opentelemetry.io/otel/trace v1.48.0 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/crypto v0.61.0 // indirect
	golang.org/x/net v0.65.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/lamoda/gonkey/v2 => ./../..

replace github.com/lamoda/gonkey/v2/checker/addons/openapi2_compliance => ./../../checker/addons/openapi2_compliance

replace github.com/lamoda/gonkey/v2/storage/aerospike => ./../../storage/aerospike

replace github.com/lamoda/gonkey/v2/storage/clickhouse => ./../../storage/clickhouse

replace github.com/lamoda/gonkey/v2/storage/mongo => ./../../storage/mongo

replace github.com/lamoda/gonkey/v2/storage/pgx => ./../../storage/pgx

replace github.com/lamoda/gonkey/v2/storage/valkey => ./../../storage/valkey

replace github.com/lamoda/gonkey/v2/storage/redis => ./../../storage/redis

replace github.com/lamoda/gonkey/v2/storage/kafka => ./../../storage/kafka
