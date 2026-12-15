package database

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

func TestIsUniqueViolation_SQLite(t *testing.T) {
	connector, err := newConnector(context.Background(), "file::memory:")
	if err != nil {
		t.Fatal(err)
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec("CREATE TABLE t (k text UNIQUE)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO t VALUES ('a')"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("INSERT INTO t VALUES ('a')")
	if !IsUniqueViolation(err) {
		t.Errorf("duplicate insert: IsUniqueViolation(%v) = false, want true", err)
	}
	if IsUniqueViolation(errors.New("plain")) {
		t.Error("plain error: want false")
	}
}

func TestName_SQLite(t *testing.T) {
	got, err := Name("file:/srv/app/data/app_test.db?_pragma=foreign_keys(1)")
	if err != nil || got != "app_test" {
		t.Errorf("Name = %q, %v; want app_test", got, err)
	}
	if _, err := Name("file::memory:"); err == nil {
		t.Error("in-memory DSN: want an error")
	}
}
