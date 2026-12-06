.PHONY: test down

test:
	@trap 'docker compose -f compose.yml down --remove-orphans' EXIT; docker compose -f compose.yml up -d --wait && GOWORK=off go test -v ./...

down:
	docker compose -f compose.yml down --remove-orphans
