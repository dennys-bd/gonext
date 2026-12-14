package database

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/uptrace/bun/dialect"
)

func TestIsUniqueViolation_Postgres(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"unique violation", &pgconn.PgError{Code: "23505"}, true},
		{"foreign key violation", &pgconn.PgError{Code: "23503"}, false},
		{"plain error", errors.New("plain error"), false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		if got := IsUniqueViolation(tt.err); got != tt.want {
			t.Errorf("%s: IsUniqueViolation = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestName_Postgres(t *testing.T) {
	got, err := Name("postgres://app:app@localhost:5432/app_test?sslmode=disable")
	if err != nil || got != "app_test" {
		t.Errorf("Name = %q, %v; want app_test", got, err)
	}
	if _, err := Name("postgres://localhost:5432"); err == nil {
		t.Error("Name with no database: want an error")
	}
}

func TestDialect_Postgres(t *testing.T) {
	if got := Dialect().Name(); got != dialect.PG {
		t.Errorf("Dialect = %s, want pg", got)
	}
}
