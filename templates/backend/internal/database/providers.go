package database

import (
	"context"
	"log/slog"

	"github.com/uptrace/bun"

	"[PROJECT-NAME]/backend/internal/config"
)

// ProvideBreaker builds the Breaker guarding the pool from cfg's
// DB_BREAKER_THRESHOLD and DB_BREAKER_OPEN_TIMEOUT.
func ProvideBreaker(cfg config.Config, logger *slog.Logger) *Breaker {
	return NewBreaker(cfg.DBBreakerThreshold, cfg.DBBreakerOpenTimeout, logger)
}

// ProvideDB wraps ConnectWithBreaker for wire, pairing the *bun.DB with a
// cleanup closure that closes it, for wire's generated cleanup chain.
func ProvideDB(ctx context.Context, dsn string, b *Breaker) (*bun.DB, func(), error) {
	db, err := ConnectWithBreaker(ctx, dsn, b)
	if err != nil {
		return nil, nil, err
	}
	return db, func() { _ = db.Close() }, nil
}
