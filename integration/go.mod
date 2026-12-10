module github.com/lamoda/gonkey/v2/integration

go 1.27

require (
	github.com/aerospike/aerospike-client-go/v5 v5.11.0
	github.com/go-sql-driver/mysql v1.10.2
	github.com/jackc/pgx/v5 v5.13.0
	github.com/lamoda/gonkey/v2 v2.0.0
	github.com/lamoda/gonkey/v2/checker/addons/openapi2_compliance v0.0.0
	github.com/lamoda/gonkey/v2/storage/aerospike v1.0.0
	github.com/lamoda/gonkey/v2/storage/mongo v1.0.0
	github.com/lamoda/gonkey/v2/storage/pgx v0.0.0
	github.com/lamoda/gonkey/v2/storage/redis v1.0.0
	github.com/lamoda/gonkey/v2/storage/valkey v1.0.0
	github.com/lib/pq v1.12.3
	github.com/redis/go-redis/v9 v9.24.1
	github.com/valkey-io/valkey-go v1.0.80
	go.mongodb.org/mongo-driver/v2 v2.10.1
)

require (
	filippo.io/edwards25519 v1.2.0 // indirect
	github.com/PuerkitoBio/purell v1.1.1 // indirect
	github.com/PuerkitoBio/urlesc v0.0.0-20170810143723-de5bf2ad4578 // indirect
	github.com/asaskevich/govalidator v0.0.0-20200907205600-7a23bdc65eef // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/go-openapi/analysis v0.20.0 // indirect
	github.com/go-openapi/errors v0.20.0 // indirect
	github.com/go-openapi/jsonpointer v1.0.4 // indirect
	github.com/go-openapi/jsonreference v0.19.5 // indirect
	github.com/go-openapi/loads v0.20.2 // indirect
	github.com/go-openapi/runtime v0.19.24 // indirect
	github.com/go-openapi/spec v0.20.3 // indirect
	github.com/go-openapi/strfmt v0.20.0 // indirect
	github.com/go-openapi/swag v0.29.3 // indirect
	github.com/go-openapi/swag/cmdutils v0.29.3 // indirect
	github.com/go-openapi/swag/conv v0.29.3 // indirect
	github.com/go-openapi/swag/fileutils v0.29.3 // indirect
	github.com/go-openapi/swag/jsonutils v0.29.3 // indirect
	github.com/go-openapi/swag/loading v0.29.3 // indirect
	github.com/go-openapi/swag/mangling v0.29.3 // indirect
	github.com/go-openapi/swag/netutils v0.29.3 // indirect
	github.com/go-openapi/swag/pools v0.29.3 // indirect
	github.com/go-openapi/swag/stringutils v0.29.3 // indirect
	github.com/go-openapi/swag/typeutils v0.29.3 // indirect
	github.com/go-openapi/swag/yamlutils v0.29.3 // indirect
	github.com/go-openapi/validate v0.20.2 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/mitchellh/mapstructure v1.4.1 // indirect
	github.com/xdg-go/scram v1.4.0 // indirect
	github.com/xdg-go/stringprep v1.0.4 // indirect
	github.com/youmark/pkcs8 v0.0.0-20240726163527-a2c0da244d78 // indirect
	github.com/yuin/gopher-lua v1.1.2 // indirect
	go.mongodb.org/mongo-driver v1.17.10 // indirect
	go.uber.org/atomic v1.12.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	go.yaml.in/yaml/v4 v4.0.0 // indirect
	golang.org/x/crypto v0.58.0 // indirect
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/lamoda/gonkey/v2 => ..

replace github.com/lamoda/gonkey/v2/checker/addons/openapi2_compliance => ../checker/addons/openapi2_compliance

replace github.com/lamoda/gonkey/v2/storage/aerospike => ../storage/aerospike

replace github.com/lamoda/gonkey/v2/storage/mongo => ../storage/mongo

replace github.com/lamoda/gonkey/v2/storage/pgx => ../storage/pgx

replace github.com/lamoda/gonkey/v2/storage/valkey => ../storage/valkey

replace github.com/lamoda/gonkey/v2/storage/redis => ../storage/redis
