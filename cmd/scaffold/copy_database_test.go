package main

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	gonext "github.com/dennys-bd/gonext"
	"github.com/dennys-bd/gonext/internal/project"
	"github.com/dennys-bd/gonext/internal/scaffold"
)

// TestCopy_DatabaseOwnership pins which dialect-owned paths each database gets.
func TestCopy_DatabaseOwnership(t *testing.T) {
	tests := []struct {
		database      string
		present, gone []string
	}{
		{"postgres", []string{"docker-compose.yml", "docker/postgres", "docker/postgres/compose.yml", "backend/internal/database/connect_postgres.go"}, []string{"docker/mysql", "data", "backend/internal/database/connect_mysql.go", "backend/internal/database/connect_sqlite.go"}},
		{"mysql", []string{"docker-compose.yml", "docker/mysql/compose.yml", "docker/mysql/initdb/create-test-db.sql", "backend/internal/database/connect_mysql.go"}, []string{"docker/postgres", "data", "backend/internal/database/connect_postgres.go", "backend/internal/database/connect_sqlite.go"}},
		{"sqlite", []string{"data/.gitkeep", "backend/internal/database/connect_sqlite.go"}, []string{"docker-compose.yml", "docker/postgres", "docker/mysql", "backend/internal/database/connect_postgres.go", "backend/internal/database/connect_mysql.go"}},
	}
	for _, tt := range tests {
		t.Run(tt.database, func(t *testing.T) {
			dest := t.TempDir()
			if err := scaffold.Copy(gonext.Templates, "templates", dest, goldenSlug, scaffold.Options{Database: tt.database}); err != nil {
				t.Fatalf("Copy: %v", err)
			}
			for _, p := range tt.present {
				if _, err := os.Stat(filepath.Join(dest, p)); err != nil {
					t.Errorf("%s: want %s written: %v", tt.database, p, err)
				}
			}
			for _, p := range tt.gone {
				if _, err := os.Stat(filepath.Join(dest, p)); err == nil {
					t.Errorf("%s: want %s skipped, it was written", tt.database, p)
				}
			}
			data, err := os.ReadFile(filepath.Join(dest, project.ConfigFile))
			if err != nil {
				t.Fatal(err)
			}
			if want := "\tDatabase: \"" + tt.database + "\",\n"; !strings.Contains(string(data), want) {
				t.Errorf("%s = %q, want a %q line", project.ConfigFile, data, want)
			}
		})
	}
}

// TestCopy_ConfigExamplesLoad uncomments the optional fields gonext.go
// documents, so an example cannot drift from what Load accepts.
func TestCopy_ConfigExamplesLoad(t *testing.T) {
	for _, database := range project.Databases {
		t.Run(database, func(t *testing.T) {
			dest := t.TempDir()
			if err := scaffold.Copy(gonext.Templates, "templates", dest, goldenSlug, scaffold.Options{Database: database}); err != nil {
				t.Fatalf("Copy: %v", err)
			}
			path := filepath.Join(dest, project.ConfigFile)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			example := regexp.MustCompile(`(?m)^\t// (Resource|Doctor): `)
			writeSettingsModule(t, dest, string(example.ReplaceAll(data, []byte("\t$1: "))))

			cfg, err := project.Load(context.Background(), dest)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Database != database || cfg.Resource.Auth == "" || len(cfg.Doctor.Skip) == 0 {
				t.Errorf("Load = %+v, want database %s and every optional field set by the examples", cfg, database)
			}
		})
	}
}

// writeSettingsModule writes content as dir's gonext.go, and a go.mod that
// resolves gonext to this checkout.
func writeSettingsModule(t *testing.T, dir, content string) {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	gonextMod, err := os.ReadFile(filepath.Join(checkout, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	// The go command refuses a module older than one it requires.
	goLine := regexp.MustCompile(`(?m)^go .+$`).FindString(string(gonextMod))
	goMod := fmt.Sprintf("module %s\n\n%s\n\nrequire %s v0.0.0\n\nreplace %s => %s\n", goldenSlug, goLine, scaffold.ModulePath, scaffold.ModulePath, checkout)
	for name, data := range map[string]string{"go.mod": goMod, project.ConfigFile: content} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// TestDatabaseOwnedPathsExist keeps the ownership table from naming a
// template path that was moved or deleted.
func TestDatabaseOwnedPathsExist(t *testing.T) {
	for p := range scaffold.DatabaseOwnedPaths() {
		if _, err := fs.Stat(gonext.Templates, "templates/"+p); err != nil {
			t.Errorf("ownership table names templates/%s, which does not exist: %v", p, err)
		}
	}
}

func containsLine(s, line string) bool {
	for len(s) > 0 {
		i := 0
		for i < len(s) && s[i] != '\n' {
			i++
		}
		if i < len(s) {
			i++
		}
		if s[:i] == line {
			return true
		}
		s = s[i:]
	}
	return false
}

func TestCopy_DatabaseTokensInEnvFiles(t *testing.T) {
	for _, tt := range []struct{ database, want string }{
		{"postgres", `DATABASE_URL = "postgres://app:app@localhost:5432/app_test?sslmode=disable"`},
		{"mysql", `DATABASE_URL = "mysql://app:app@localhost:3306/app_test"`},
		{"sqlite", `DATABASE_URL = "file:{{config_root}}/data/app_test.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_txlock=immediate"`},
	} {
		dest := t.TempDir()
		if err := scaffold.Copy(gonext.Templates, "templates", dest, goldenSlug, scaffold.Options{Database: tt.database}); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dest, "mise.test.toml"))
		if err != nil {
			t.Fatal(err)
		}
		if !containsLine(string(data), tt.want+"\n") {
			t.Errorf("%s: mise.test.toml lacks %s:\n%s", tt.database, tt.want, data)
		}
		if tt.database == "mysql" {
			compose, err := os.ReadFile(filepath.Join(dest, "docker-compose.yml"))
			if err != nil {
				t.Fatal(err)
			}
			if !containsLine(string(compose), "  - docker/mysql/compose.yml\n") {
				t.Errorf("mysql docker-compose.yml does not include docker/mysql/compose.yml:\n%s", compose)
			}
		}
	}
}
