package database

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

func TestIsUniqueViolation_MySQL(t *testing.T) {
	if !IsUniqueViolation(&mysql.MySQLError{Number: 1062}) {
		t.Error("1062: want true")
	}
	if IsUniqueViolation(&mysql.MySQLError{Number: 1452}) {
		t.Error("1452: want false")
	}
	if IsUniqueViolation(errors.New("plain")) {
		t.Error("plain error: want false")
	}
}

func TestMySQLConfig(t *testing.T) {
	tests := []struct{ dsn, addr, db, user string }{
		{"mysql://app:app@localhost:3306/app_test", "localhost:3306", "app_test", "app"},
		{"app:app@tcp(localhost:3306)/app", "localhost:3306", "app", "app"},
	}
	for _, tt := range tests {
		cfg, err := mysqlConfig(tt.dsn)
		if err != nil {
			t.Fatalf("mysqlConfig(%q): %v", tt.dsn, err)
		}
		if cfg.Addr != tt.addr || cfg.DBName != tt.db || cfg.User != tt.user || !cfg.ParseTime || !cfg.ClientFoundRows {
			t.Errorf("mysqlConfig(%q) = %+v", tt.dsn, cfg)
		}
	}
	cfg, err := mysqlConfig("mysql://app:p%40ss%25w@localhost:3306/app")
	if err != nil || cfg.Passwd != "p@ss%w" {
		t.Errorf("percent-encoded password: got %q, %v; want p@ss%%w", cfg.Passwd, err)
	}
	if _, err := mysqlConfig("mysql://app:p%zzss@localhost:3306/app"); err == nil || strings.Contains(err.Error(), "p%zzss") {
		t.Errorf("malformed URL: got %v; want an error without the password", err)
	}
	if got, err := Name("mysql://app:app@localhost:3306/app_test"); err != nil || got != "app_test" {
		t.Errorf("Name = %q, %v; want app_test", got, err)
	}
}
