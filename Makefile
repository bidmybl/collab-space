.PHONY: migrate-up migrate-down migrate-version migrate-create migrate-test-up test

migrate-up:
	@set -a; . ./.env; set +a; \
	migrate -path migrations -database "$$DATABASE_URL" up

migrate-down:
	@set -a; . ./.env; set +a; \
	migrate -path migrations -database "$$DATABASE_URL" down 1

migrate-version:
	@set -a; . ./.env; set +a; \
	migrate -path migrations -database "$$DATABASE_URL" version

migrate-test-up:
	@set -a; . ./.env; set +a; \
	migrate -path migrations -database "$$TEST_DATABASE_URL" up

migrate-create:
	@test -n "$(name)" || (echo "Usage: make migrate-create name=create_something"; exit 1)
	migrate create -ext sql -dir migrations -seq $(name)

test:
	@set -a; . ./.env; set +a; \
	set -e; \
	go fmt ./...; \
	go mod tidy; \
	go vet ./...; \
	golangci-lint run ./...; \
	go test ./...; \
	go test -race ./...; \
