.PHONY: migrate-up migrate-down migrate-version migrate-create

migrate-up:
	@set -a; . ./.env; set +a; \
	migrate -path migrations -database "$$DATABASE_URL" up

migrate-down:
	@set -a; . ./.env; set +a; \
	migrate -path migrations -database "$$DATABASE_URL" down 1

migrate-version:
	@set -a; . ./.env; set +a; \
	migrate -path migrations -database "$$DATABASE_URL" version

migrate-create:
	@test -n "$(name)" || (echo "Usage: make migrate-create name=create_something"; exit 1)
	migrate create -ext sql -dir migrations -seq $(name)