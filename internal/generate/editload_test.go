package generate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// editProject builds a temp project the domain loader can type-check:
// golden's go.mod (its gonext replace made absolute), go.sum and
// backend/{internal,example}, then the product-all resource over it.
func editProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	golden, err := filepath.Abs(filepath.Join("..", "..", "golden"))
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Dir(golden)
	mod, err := os.ReadFile(filepath.Join(golden, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	mod = []byte(strings.Replace(string(mod), "github.com/dennys-bd/gonext => ..", "github.com/dennys-bd/gonext => "+repo, 1))
	if err := os.WriteFile(filepath.Join(root, "go.mod"), mod, 0o644); err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(golden, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.sum"), sum, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"backend/internal", "backend/example", "docs/bruno/example"} {
		copyTree(t, filepath.Join(golden, filepath.FromSlash(dir)), filepath.Join(root, filepath.FromSlash(dir)))
	}
	copyTree(t, filepath.Join("testdata", "resource", "product-all"), root)
	return root
}

func TestLoadDomain(t *testing.T) {
	root := editProject(t)
	load, err := loadDomain(context.Background(), root, "example", nil, true)
	if err != nil {
		t.Fatalf("loadDomain: %v", err)
	}
	for _, rel := range []string{
		"backend/example/domain/product.go",
		"backend/example/internal/application/product_service_test.go",
		"backend/example/internal/infrastructure/postgres/product_repository_test.go",
	} {
		lf := load.files[rel]
		if lf == nil || lf.rel != rel || lf.info == nil || lf.syntax == nil || load.byAbs[lf.abs] != lf {
			t.Errorf("file %s not loaded: %+v", rel, lf)
		}
	}
	for _, lf := range load.files {
		if !strings.HasPrefix(lf.rel, "backend/example/") {
			t.Errorf("file outside the domain loaded: %s", lf.rel)
		}
	}
}

func TestLoadDomain_DoesNotCompile(t *testing.T) {
	root := editProject(t)
	abs := filepath.Join(root, "backend", "example", "domain", "product.go")
	if err := os.WriteFile(abs, []byte("package domain\n\nvar broken int = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := loadDomain(context.Background(), root, "example", nil, false)
	if err == nil || !strings.Contains(err.Error(), "product.go") {
		t.Fatalf("err = %v, want a type error naming product.go", err)
	}
}

func TestResolveResource(t *testing.T) {
	root := editProject(t)
	load, err := loadDomain(context.Background(), root, "example", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolveResource(load, "product")
	if err != nil {
		t.Fatalf("resolveResource: %v", err)
	}
	if res.table != "products" || res.pascal != "Product" || res.camel != "product" {
		t.Errorf("names = %q %q %q", res.table, res.pascal, res.camel)
	}
	if res.entity == nil || res.row == nil || res.body == nil || res.item == nil {
		t.Errorf("types not resolved: %+v", res)
	}
	if res.createSvc == nil || res.updateSvc == nil || res.repoCreate == nil || res.repoUpdate == nil || res.notFound == nil || res.conflict != nil {
		t.Errorf("functions not resolved: %+v", res)
	}
	var names []string
	for _, f := range res.fields {
		names = append(names, f.Name+":"+f.Type.Token)
	}
	if strings.Join(names, " ") != "title:string price:int" {
		t.Errorf("fields = %v", names)
	}
	if _, err := resolveResource(load, "widget"); err == nil || err.Error() != "no resource widget in backend/example/domain" {
		t.Errorf("err = %v", err)
	}
}

func TestApplyFileEdits(t *testing.T) {
	src := []byte("abcdef")
	got, err := applyFileEdits(src, []textEdit{{start: 1, end: 2, text: "B"}, {start: 4, end: 4, text: "x"}, {start: 4, end: 4, text: "y"}})
	if err != nil || string(got) != "aBcdxyef" {
		t.Errorf("applyFileEdits = %q, %v; want aBcdxyef", got, err)
	}
	if _, err := applyFileEdits(src, []textEdit{{start: 1, end: 3}, {start: 2, end: 4}}); err == nil {
		t.Error("overlapping edits: expected an error")
	}
}

func TestResolveResource_RefusesUnsafeTableName(t *testing.T) {
	root := editProject(t)
	rewriteFile(t, root, relRepo, `bun:"table:products"`, `bun:"table:../../evil"`)
	load, err := loadDomain(context.Background(), root, "example", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = resolveResource(load, "product")
	if err == nil || !strings.Contains(err.Error(), `table "../../evil", not a plain SQL name`) {
		t.Errorf("err = %v", err)
	}
}
