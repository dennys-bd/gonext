package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/schema"
)

// postgresUniqueViolationCode is Postgres' SQLSTATE for unique_violation.
const postgresUniqueViolationCode = "23505"

// Dialect returns the Bun dialect for this project's database, Postgres.
func Dialect() schema.Dialect { return pgdialect.New() }

func newConnector(ctx context.Context, dsn string) (driver.Connector, error) {
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parsing database url: %w", err)
	}
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}
	return poolConnector{Connector: stdlib.GetPoolConnector(pool), pool: pool}, nil
}

// poolConnector closes pgxpool with the *sql.DB, which owns no pool of its
// own here: pgxpool does the pooling underneath.
type poolConnector struct {
	driver.Connector
	pool *pgxpool.Pool
}

func (c poolConnector) Close() error {
	c.pool.Close()
	return nil
}

func configurePool(*sql.DB) {}

// IsUniqueViolation reports whether err is Postgres' unique_violation (SQLSTATE 23505).
func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == postgresUniqueViolationCode
}

// Name returns the database name dsn connects to.
func Name(dsn string) (string, error) {
	u, err := url.Parse(dsn)
	if err != nil {
		// url.Error quotes the whole URL, password included.
		return "", errors.New("parsing database url: not a valid URL")
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" {
		return "", errors.New("database url names no database")
	}
	return name, nil
}
