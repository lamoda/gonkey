#!/bin/sh
set -eu

cd "$(dirname "$0")"
project="gonkey-integration-$$"

compose() {
    docker compose -f compose.yml --project-name "$project" "$@"
}

cleanup() {
    status=$?
    trap - EXIT
    compose down --volumes --remove-orphans || {
        if [ "$status" -eq 0 ]; then
            status=1
        fi
    }
    exit "$status"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

compose up -d kafka
GONKEY_TEST_KAFKA_ADDR=$(compose port kafka 9094)
export GONKEY_TEST_KAFKA_ADDR
compose exec -T kafka sh -c 'echo "$1" > /tmp/external-address' sh "$GONKEY_TEST_KAFKA_ADDR"

compose up -d --wait --wait-timeout 180
postgres_addr=$(compose port postgres 5432)
mysql_addr=$(compose port mysql 3306)
mongo_addr=$(compose port mongo 27017)
clickhouse_addr=$(compose port clickhouse 9000)
clickhouse_http_addr=$(compose port clickhouse 8123)
GONKEY_TEST_AEROSPIKE_ADDR=$(compose port aerospike 3000)
GONKEY_TEST_VALKEY_ADDR=$(compose port valkey 6379)
GONKEY_TEST_REDIS_ADDR=$(compose port redis 6379)

export GONKEY_TEST_POSTGRES_DSN="postgres://gonkey:gonkey@$postgres_addr/gonkey_test?sslmode=disable"
export GONKEY_TEST_MYSQL_DSN="gonkey:gonkey@tcp($mysql_addr)/gonkey_test"
export GONKEY_TEST_MONGO_URI="mongodb://$mongo_addr"
export GONKEY_TEST_CLICKHOUSE_DSN="clickhouse://gonkey:gonkey@$clickhouse_addr/gonkey_test"
export GONKEY_TEST_CLICKHOUSE_HTTP_DSN="http://gonkey:gonkey@$clickhouse_http_addr/gonkey_test"
export GONKEY_TEST_AEROSPIKE_ADDR GONKEY_TEST_VALKEY_ADDR GONKEY_TEST_REDIS_ADDR

GOWORK=off go test -count=1 -v ./...
