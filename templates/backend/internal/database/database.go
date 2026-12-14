// Package database provides the cross-cutting Postgres connection pool
// shared by every domain: Connect builds a pgx-backed pool and hands back a
// *bun.DB for domains to query through.
package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// Connect builds a pgxpool.Pool for dsn and returns it as a *bun.DB, still
// backed by pgxpool underneath, with no circuit breaker.
func Connect(ctx context.Context, dsn string) (*bun.DB, error) {
	return ConnectWithBreaker(ctx, dsn, nil)
}

// ConnectWithBreaker is Connect with every call gated by b, which rejects
// them with ErrUnavailable while open; a nil b disables the gate.
func ConnectWithBreaker(ctx context.Context, dsn string, b *Breaker) (*bun.DB, error) {
	poolCfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parsing database url: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	connector := stdlib.GetPoolConnector(pool)
	if b != nil {
		connector = gatedConnector{inner: connector, breaker: b}
	}
	sqldb := sql.OpenDB(connector)
	// No idle connections: pgxpool owns pooling, and every statement, BEGIN
	// and ping must reach Connector.Connect, which is where the breaker gates.
	sqldb.SetMaxIdleConns(0)
	db := bun.NewDB(sqldb, pgdialect.New())

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	return db, nil
}

type gatedConnector struct {
	inner   driver.Connector
	breaker *Breaker
}

func (c gatedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if !c.breaker.allow() {
		return nil, ErrUnavailable
	}
	conn, err := c.inner.Connect(ctx)
	c.breaker.record(err)
	return conn, err
}

func (c gatedConnector) Driver() driver.Driver { return c.inner.Driver() }
