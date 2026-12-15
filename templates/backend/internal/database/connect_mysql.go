package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/uptrace/bun/dialect/mysqldialect"
	"github.com/uptrace/bun/schema"
)

// mysqlDuplicateEntry is MySQL's error number for a duplicate key.
const mysqlDuplicateEntry = 1062

// Dialect returns the Bun dialect for this project's database, MySQL.
func Dialect() schema.Dialect { return mysqldialect.New() }

func newConnector(_ context.Context, dsn string) (driver.Connector, error) {
	cfg, err := mysqlConfig(dsn)
	if err != nil {
		return nil, err
	}
	// ponytail: zero idle connections means one MySQL connect per statement;
	// gate at the driver.Conn level instead if that shows up in latency.
	return mysql.NewConnector(cfg)
}

// mysqlConfig accepts a mysql:// URL or the driver's native DSN.
func mysqlConfig(dsn string) (*mysql.Config, error) {
	cfg, err := parseMySQLDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("parsing database url: %w", err)
	}
	cfg.ParseTime = true
	// RowsAffected counts matched rows, as on Postgres and SQLite, so an
	// update that changes nothing is not mistaken for a missing row.
	cfg.ClientFoundRows = true
	return cfg, nil
}

func parseMySQLDSN(dsn string) (*mysql.Config, error) {
	if !strings.HasPrefix(dsn, "mysql://") {
		return mysql.ParseDSN(dsn)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		// url.Error quotes the whole URL, password included.
		return nil, errors.New("not a valid mysql:// URL")
	}
	native := "tcp(" + u.Host + ")" + u.Path
	if u.RawQuery != "" {
		native += "?" + u.RawQuery
	}
	cfg, err := mysql.ParseDSN(native)
	if err != nil {
		return nil, err
	}
	// The driver's DSN never percent-decodes credentials, so they come from the URL.
	cfg.User = u.User.Username()
	cfg.Passwd, _ = u.User.Password()
	return cfg, nil
}

func configurePool(*sql.DB) {}

// IsUniqueViolation reports whether err is MySQL's duplicate-entry error (1062).
func IsUniqueViolation(err error) bool {
	var myErr *mysql.MySQLError
	return errors.As(err, &myErr) && myErr.Number == mysqlDuplicateEntry
}

// Name returns the database name dsn connects to.
func Name(dsn string) (string, error) {
	cfg, err := mysqlConfig(dsn)
	if err != nil {
		return "", err
	}
	if cfg.DBName == "" {
		return "", errors.New("database url names no database")
	}
	return cfg.DBName, nil
}
