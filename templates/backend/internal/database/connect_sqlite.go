package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"path/filepath"
	"strings"

	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/schema"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Dialect returns the Bun dialect for this project's database, SQLite.
func Dialect() schema.Dialect { return sqlitedialect.New() }

func newConnector(_ context.Context, dsn string) (driver.Connector, error) {
	return dsnConnector{dsn: dsn, driver: &sqlite.Driver{}}, nil
}

type dsnConnector struct {
	dsn    string
	driver driver.Driver
}

func (c dsnConnector) Connect(context.Context) (driver.Conn, error) { return c.driver.Open(c.dsn) }
func (c dsnConnector) Driver() driver.Driver                        { return c.driver }

// SQLite takes one writer at a time; a single connection queues writes
// instead of failing them with SQLITE_BUSY.
func configurePool(db *sql.DB) { db.SetMaxOpenConns(1) }

// IsUniqueViolation reports whether err is SQLite's unique or primary-key
// constraint violation.
func IsUniqueViolation(err error) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	code := sqliteErr.Code()
	return code == sqlite3.SQLITE_CONSTRAINT_UNIQUE || code == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
}

// Name returns the database file's base name without its extension.
func Name(dsn string) (string, error) {
	path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
	if path == "" || path == ":memory:" {
		return "", errors.New("database url names no database file")
	}
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base)), nil
}
