package storage

import (
	"path/filepath"
	"testing"
)

func TestOpenSQLiteCreatesDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "app.db")
	db, err := OpenSQLite(path)
	if err != nil {
		t.Fatalf("open SQLite: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec("CREATE TABLE healthcheck (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatalf("execute database statement: %v", err)
	}
}

func TestOpenSQLiteRequiresPath(t *testing.T) {
	if _, err := OpenSQLite(""); err == nil {
		t.Fatal("expected empty path to be rejected")
	}
}
