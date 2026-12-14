package generate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// rewriteFile replaces old with new in root/rel, failing when old is absent.
func rewriteFile(t *testing.T, root, rel, old, new string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s does not contain %q", rel, old)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(data), old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRenameEdits(t *testing.T) {
	root := editProject(t)
	devFile := filepath.Join(root, "backend", "example", "internal", "application", "describe.go")
	dev := "package application\n\nimport \"golden-app/backend/example/domain\"\n\nfunc describe(p domain.Product) string { return p.Title }\n"
	if err := os.WriteFile(devFile, []byte(dev), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	load, err := loadDomain(ctx, root, "example", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolveResource(load, "product")
	if err != nil {
		t.Fatal(err)
	}
	ops, err := validateEdit(ResourceEditSpec{Domain: "example", Name: "product", Rename: []FieldRename{{Old: "title", New: "name"}}}, res.fields)
	if err != nil {
		t.Fatal(err)
	}
	overlay, err := applyEdits(load, renameEdits(load, res, ops.renames), nil)
	if err != nil {
		t.Fatalf("applyEdits: %v", err)
	}
	got := map[string]string{}
	for abs, data := range overlay {
		got[load.byAbs[abs].rel] = string(data)
	}
	wants := map[string][]string{
		"backend/example/domain/product.go":                                          {"Name      string"},
		"backend/example/internal/infrastructure/sqlrepo/product_repository.go":      {"Name      string    `bun:\"name\"`", "Name:      product.Name,", `Column("name", "price", "updated_at")`},
		"backend/example/internal/application/product_service.go":                    {"name string, price int", "Name:      name,"},
		"backend/example/internal/application/describe.go":                           {"return p.Name"},
		"backend/example/internal/presentation/product.go":                           {"`json:\"name\" minLength:\"1\" maxLength:\"255\"`", "in.Body.Name"},
		"backend/example/internal/presentation/product_test.go":                      {`"name": "demo"`},
		"backend/example/internal/infrastructure/sqlrepo/product_repository_test.go": {"a.Name == b.Name"},
	}
	for rel, subs := range wants {
		for _, sub := range subs {
			if !strings.Contains(got[rel], sub) {
				t.Errorf("%s lacks %q:\n%s", rel, sub, got[rel])
			}
		}
		if strings.Contains(got[rel], "Title") || strings.Contains(got[rel], `"title"`) {
			t.Errorf("%s still names title:\n%s", rel, got[rel])
		}
	}
	if _, err := loadDomain(ctx, root, "example", overlay, true); err != nil {
		t.Fatalf("renamed domain does not type-check: %v", err)
	}
}
