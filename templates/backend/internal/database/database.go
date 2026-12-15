// Package database provides the cross-cutting connection pool shared by
// every domain: Connect opens the project's database and hands back a
// *bun.DB for domains to query through.
package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"

	"github.com/uptrace/bun"
)

// Connect opens the database at dsn as a *bun.DB, with no circuit breaker.
func Connect(ctx context.Context, dsn string) (*bun.DB, error) {
	return ConnectWithBreaker(ctx, dsn, nil)
}

// ConnectWithBreaker is Connect with every call gated by b, which rejects
// them with ErrUnavailable while open; a nil b disables the gate.
func ConnectWithBreaker(ctx context.Context, dsn string, b *Breaker) (*bun.DB, error) {
	connector, err := newConnector(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if b != nil {
		connector = gatedConnector{inner: connector, breaker: b}
	}
	sqldb := sql.OpenDB(connector)
	// No idle connections: every statement, BEGIN and ping must reach
	// Connector.Connect, which is where the breaker gates.
	sqldb.SetMaxIdleConns(0)
	configurePool(sqldb)
	db := bun.NewDB(sqldb, Dialect())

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

// Close releases the inner connector's pool; sql.DB.Close calls it.
func (c gatedConnector) Close() error {
	if closer, ok := c.inner.(io.Closer); ok {
		return closer.Close()
	}
	return nil
}
