# Makefile

.PHONY: db-status db-up db-down

DATABASE_PATH ?= db.sqlite

# Checks what migrations have been applied
db-status:
	goose -dir db/migrations sqlite3 "$(DATABASE_PATH)" status

# Pushes new migrations to the database
db-up:
	goose -dir db/migrations sqlite3 "$(DATABASE_PATH)" up

# Rolls back the most recent migration
db-down:
	goose -dir db/migrations sqlite3 "$(DATABASE_PATH)" down
