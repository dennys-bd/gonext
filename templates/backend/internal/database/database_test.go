package database_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"[PROJECT-NAME]/backend/internal/database"
	"[PROJECT-NAME]/backend/internal/database/dbtest"
)

func TestConnect_Success(t *testing.T) {
	db, err := database.Connect(context.Background(), dbtest.DSN(t))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = db.Close() }()

	if err := db.PingContext(context.Background()); err != nil {
		t.Fatalf("ping after connect: %v", err)
	}
}

func TestConnect_InvalidDSN(t *testing.T) {
	_, err := database.Connect(context.Background(), "not-a-valid-dsn")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestConnect_ClosedBreakerLetsQueriesThrough(t *testing.T) {
	ctx := context.Background()
	db, err := database.ConnectWithBreaker(ctx, dbtest.DSN(t), database.NewBreaker(1, time.Hour, discardLogger()))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = db.Close() }()

	var n int
	if err := db.NewSelect().ColumnExpr("1").Scan(ctx, &n); err != nil {
		t.Fatalf("select through a closed breaker: %v", err)
	}
	if n != 1 {
		t.Errorf("selected %d, want 1", n)
	}
}

func TestConnect_OpenBreakerRejectsEveryCall(t *testing.T) {
	ctx := context.Background()
	b := database.NewBreaker(1, time.Hour, discardLogger())
	db, err := database.ConnectWithBreaker(ctx, dbtest.DSN(t), b)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer func() { _ = db.Close() }()

	database.RecordFailure(b, errors.New("connection refused"))

	if err := db.PingContext(ctx); !errors.Is(err, database.ErrUnavailable) {
		t.Errorf("ping err = %v, want ErrUnavailable", err)
	}
	var n int
	if err := db.NewSelect().ColumnExpr("1").Scan(ctx, &n); !errors.Is(err, database.ErrUnavailable) {
		t.Errorf("select err = %v, want ErrUnavailable", err)
	}
	if _, err := db.BeginTx(ctx, nil); !errors.Is(err, database.ErrUnavailable) {
		t.Errorf("begin err = %v, want ErrUnavailable", err)
	}
}
