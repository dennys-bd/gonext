package scaffold

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dennys-bd/gonext/internal/project"
)

// DatabaseDefault is the database a project gets when none is chosen.
const DatabaseDefault = "postgres"

// databasePaths maps a template-relative path to the databases that own it.
// A path in no entry is written for every database.
var databasePaths = map[string][]string{
	"docker-compose.yml": {"postgres", "mysql"},
	"docker/postgres":    {"postgres"},
	"docker/mysql":       {"mysql"},
	"data":               {"sqlite"},

	"backend/internal/database/connect_postgres.go":      {"postgres"},
	"backend/internal/database/connect_postgres_test.go": {"postgres"},
	"backend/internal/database/connect_mysql.go":         {"mysql"},
	"backend/internal/database/connect_mysql_test.go":    {"mysql"},
	"backend/internal/database/connect_sqlite.go":        {"sqlite"},
	"backend/internal/database/connect_sqlite_test.go":   {"sqlite"},
}

const sqlitePragmas = "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"

// databaseURLs holds each database's [DATABASE-URL] and [DATABASE-URL-TEST].
// SQLite's are absolute through mise's config_root because go test runs
// every package from its own directory.
var databaseURLs = map[string][2]string{
	"postgres": {"postgres://app:app@localhost:5432/app?sslmode=disable", "postgres://app:app@localhost:5432/app_test?sslmode=disable"},
	"mysql":    {"mysql://app:app@localhost:3306/app", "mysql://app:app@localhost:3306/app_test"},
	"sqlite":   {"file:{{config_root}}/data/app.db" + sqlitePragmas, "file:{{config_root}}/data/app_test.db" + sqlitePragmas},
}

// ParseDatabase validates a --database value; "" means DatabaseDefault.
func ParseDatabase(name string) (string, error) {
	if name == "" {
		return DatabaseDefault, nil
	}
	if !slices.Contains(project.Databases, name) {
		return "", fmt.Errorf("unknown database %q: choose postgres, mysql or sqlite", name)
	}
	return name, nil
}

// DatabaseOwnedPaths returns a copy of the template paths that only some
// databases receive, each with its owners.
func DatabaseOwnedPaths() map[string][]string {
	out := make(map[string][]string, len(databasePaths))
	for p, owners := range databasePaths {
		out[p] = slices.Clone(owners)
	}
	return out
}

func skipsDatabasePath(rel, database string) bool {
	for p, owners := range databasePaths {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return !slices.Contains(owners, database)
		}
	}
	return false
}

func tokenReplacer(slug, database string) *strings.Replacer {
	urls := databaseURLs[database]
	return strings.NewReplacer(
		projectNameToken, slug,
		"[DATABASE-URL-TEST]", urls[1],
		"[DATABASE-URL]", urls[0],
		"[DATABASE]", database,
	)
}
