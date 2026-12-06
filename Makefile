export GO111MODULE=on

REPO=lamoda
NAME=gonkey
VERSION=$(shell git describe --tags 2> /dev/null || git rev-parse --short HEAD)

DOCKER_TAG ?= latest

.PHONY: @dockerbuild @push @stub test test-integration

build: @build

@dockerbuild:
	docker build --force-rm --pull -t $(REPO)/$(NAME):$(DOCKER_TAG) .

@build:
	cd cmd/gonkey && go build -a -o ../../gonkey .

@push:
	docker push $(REPO)/$(NAME):$(DOCKER_TAG)

@stub:
	echo "VERSION=$(VERSION)" > .artifact

test:
	go test -v ./... && (cd storage/aerospike && go test -v ./...) && (cd storage/valkey && go test -v ./...)

test-integration:
	sh integration/run.sh

lint:
	docker run --rm -v $(PWD):/app -w /app golangci/golangci-lint:v2.11.4 golangci-lint run -v

fmt:
	docker run --rm -v $(PWD):/app -w /app golangci/golangci-lint:v2.11.4 golangci-lint fmt -v
