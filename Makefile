.PHONY: install web api db-up db-down migrate generate check frontend-check backend-check

install:
	npm --prefix web install

web:
	npm --prefix web run dev

api:
	go -C api run ./cmd/server

db-up:
	docker compose up -d postgres

db-down:
	docker compose down

migrate:
	goose -dir api/internal/database/migrations postgres "$${DATABASE_URL}" up

generate:
	cd api && sqlc generate

check: frontend-check backend-check

frontend-check:
	npm --prefix web run format:check
	npm --prefix web run lint
	npm --prefix web run typecheck
	npm --prefix web run test
	npm --prefix web run build

backend-check:
	@unformatted="$$(gofmt -l api)"; \
	if [ -n "$$unformatted" ]; then \
		printf '%s\n' 'The following Go files need formatting:' "$$unformatted"; \
		exit 1; \
	fi
	go -C api vet ./...
	go -C api test -race ./...
	go -C api build -o /tmp/overworld-atlas-server ./cmd/server
