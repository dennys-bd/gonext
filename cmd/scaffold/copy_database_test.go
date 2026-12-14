package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	gonext "github.com/dennys-bd/gonext"
	"github.com/dennys-bd/gonext/internal/scaffold"
)

// TestCopy_DatabaseOwnership pins which dialect-owned paths each database gets.
func TestCopy_DatabaseOwnership(t *testing.T) {
	tests := []struct {
		database      string
		present, gone []string
	}{
		{"postgres", []string{"docker-compose.yml", "docker/postgres", "backend/internal/database/connect_postgres.go"}, []string{"backend/internal/database/connect_mysql.go", "backend/internal/database/connect_sqlite.go"}},
		{"mysql", []string{"docker-compose.yml", "backend/internal/database/connect_mysql.go"}, []string{"docker/postgres", "backend/internal/database/connect_postgres.go", "backend/internal/database/connect_sqlite.go"}},
		{"sqlite", []string{"backend/internal/database/connect_sqlite.go"}, []string{"docker-compose.yml", "docker/postgres", "backend/internal/database/connect_postgres.go", "backend/internal/database/connect_mysql.go"}},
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
			data, err := os.ReadFile(filepath.Join(dest, "gonext.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			if want := "database: " + tt.database + "\n"; !containsLine(string(data), want) {
				t.Errorf("gonext.yaml = %q, want a %q line", data, want)
			}
		})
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
