package makemigrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// copyDomain copies src/{migrations,internal/infrastructure/sqlrepo} into a
// fresh project root's backend/<domain>.
func copyDomain(t *testing.T, src, domain string) string {
	t.Helper()
	root := t.TempDir()
	for _, sub := range []string{"migrations", "internal/infrastructure/sqlrepo"} {
		from := filepath.Join(src, filepath.FromSlash(sub))
		entries, err := os.ReadDir(from)
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(root, "backend", domain, filepath.FromSlash(sub))
		if err := os.MkdirAll(to, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join(from, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(to, e.Name()), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return root
}

func TestRun_NoChangeOnShippedDomains(t *testing.T) {
	for _, tt := range []struct{ src, domain string }{
		{"../../golden/backend/users", "users"},
		{"../../golden/backend/example", "example"},
		{"../generate/testdata/resource/product-all/backend/example", "example"},
	} {
		t.Run(tt.src, func(t *testing.T) {
			root := copyDomain(t, tt.src, tt.domain)
			rel, err := Run(root, tt.domain, Options{Database: "postgres", Rename: never, Warn: func(string) {}})
			if err != nil || rel != "" {
				t.Errorf("Run = %q, %v; want no change", rel, err)
			}
		})
	}
}

func TestRun_WritesAddColumnAndIndex(t *testing.T) {
	root := copyDomain(t, "../../golden/backend/example", "example")
	repo := filepath.Join(root, "backend/example/internal/infrastructure/sqlrepo/stub_repository.go")
	data, err := os.ReadFile(repo)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(data), "\tName      string    `bun:\"name\"`\n",
		"\tName      string    `bun:\"name\"`\n\tSku       string    `bun:\"sku,unique,default:''\"`\n", 1)
	if edited == string(data) {
		t.Fatal("stubRow's Name field not found; update the fixture edit")
	}
	if err := os.WriteFile(repo, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	rel, err := Run(root, "example", Options{Database: "postgres", Rename: never, Warn: func(string) {}})
	if err != nil {
		t.Fatal(err)
	}
	if rel != "backend/example/migrations/0002_auto_add_sku_to_stubs_and_more.go" {
		t.Errorf("Run wrote %q", rel)
	}
	src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`dbmigrate.AddColumn("stubs", dbmigrate.Col("sku", dbmigrate.String).DefaultTo("''")),`,
		`dbmigrate.CreateIndex("stubs", "stubs_sku_key", true, "sku"),`,
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("migration lacks %s:\n%s", want, src)
		}
	}
	if rel, err := Run(root, "example", Options{Database: "postgres", Rename: never, Warn: func(string) {}}); err != nil || rel != "" {
		t.Errorf("second Run = %q, %v; want no change", rel, err)
	}
}

func TestRun_SQLiteRefusesRetype(t *testing.T) {
	root := copyDomain(t, "../../golden/backend/example", "example")
	repo := filepath.Join(root, "backend/example/internal/infrastructure/sqlrepo/stub_repository.go")
	data, _ := os.ReadFile(repo)
	if err := os.WriteFile(repo, []byte(strings.Replace(string(data), "Name      string    `bun:\"name\"`", "Name      int64     `bun:\"name\"`", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Run(root, "example", Options{Database: "sqlite", Rename: never, Warn: func(string) {}})
	if err == nil || err.Error() != "sqlite cannot change a column's type (stubs.name); write that migration by hand" {
		t.Errorf("Run: got %v", err)
	}
}
