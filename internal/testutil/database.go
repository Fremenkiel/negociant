package testutil

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// Opens an empty database in memory and runs the "Up" part of every migration.
func NewDatabase(t *testing.T) *sql.DB {
	t.Helper()

	database, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	// Every connection to ":memory:" is a new database, so keep one connection.
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() })

	_, file, _, _ := runtime.Caller(0)
	files, err := filepath.Glob(filepath.Join(filepath.Dir(file), "../../db/migrations/*.sql"))
	if err != nil {
		t.Fatal(err)
	}

	for _, file := range files {
		migration, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		up, _, _ := strings.Cut(string(migration), "-- +goose Down")
		if _, err := database.Exec(up); err != nil {
			t.Fatalf("migration %s: %v", filepath.Base(file), err)
		}
	}

	return database
}
