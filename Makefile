# Makefile

.PHONY: generate db-status db-up db-down test dev

DATABASE_PATH ?= db.sqlite

# Generates all sqlc models
generate:
	sqlc generate

# Checks what migrations have been applied
db-status:
	goose -dir db/migrations sqlite3 "$(DATABASE_PATH)" status

# Pushes new migrations to the database
db-up:
	goose -dir db/migrations sqlite3 "$(DATABASE_PATH)" up

# Rolls back the most recent migration
db-down:
	goose -dir db/migrations sqlite3 "$(DATABASE_PATH)" down

# Run all tests in the project quietly
test:
	go test ./...

# Development
dev:
	APP_ENV=development go run ./cmd/server/main.go
