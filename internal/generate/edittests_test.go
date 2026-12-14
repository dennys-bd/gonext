package generate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

const (
	relSvcT  = "backend/example/internal/application/product_service_test.go"
	relPresT = "backend/example/internal/presentation/product_test.go"
)

func TestTests_Add(t *testing.T) {
	root := editProject(t)
	spec := ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}}
	files, skipped, err := anchorEdit(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped = %+v", skipped)
	}
	assertContains(t, files, relPgT, "a.Price == b.Price &&\n\t\ta.Sku == b.Sku &&", `updated.Price != 43 || updated.Sku != "demo-updated"`)
	assertContains(t, files, relSvcT, `created.Price != 42 || created.Sku != "demo"`, `updated.Price != 43 || updated.Sku != "demo-updated"`)
	assertContains(t, files, relMemT, `updated.Price != 43 || updated.Sku != "demo-updated"`)
	assertContains(t, files, relPresT, `map[string]any{"title": "demo", "price": 42, "sku": "demo"}`, `map[string]any{"title": "demo-updated", "price": 43, "sku": "demo-updated"}`)
	overlay, err := anchorOverlay(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadDomain(context.Background(), root, "example", overlay, true); err != nil {
		t.Fatalf("edited domain does not type-check: %v", err)
	}
}

func TestTests_RemoveCompiles(t *testing.T) {
	root := editProject(t)
	spec := ResourceEditSpec{Remove: []FieldRemove{{Name: "title"}}}
	files, _, err := anchorEdit(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, files, relSvcT, `created.ID == "" || created.Price != 42`)
	assertContains(t, files, relPresT, `map[string]any{"price": 42}`)
	overlay, err := anchorOverlay(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadDomain(context.Background(), root, "example", overlay, true); err != nil {
		t.Fatalf("edited domain does not type-check: %v", err)
	}
}

func TestTests_StaleUseSkipsTheFile(t *testing.T) {
	root := editProject(t)
	extra := "package application\n\nimport (\n\t\"testing\"\n\n\t\"golden-app/backend/example/domain\"\n)\n\nfunc TestProductTitleHelper(t *testing.T) {\n\t_ = domain.Product{}.Title\n}\n"
	if err := os.WriteFile(filepath.Join(root, "backend", "example", "internal", "application", "extra_test.go"), []byte(extra), 0o644); err != nil {
		t.Fatal(err)
	}
	_, skipped, err := anchorEdit(t, root, ResourceEditSpec{Remove: []FieldRemove{{Name: "title"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := SkippedFile{Path: "backend/example/internal/application/extra_test.go", Reason: "uses Title outside the generated shape"}
	if len(skipped) != 1 || skipped[0] != want {
		t.Fatalf("skipped = %+v, want [%+v]", skipped, want)
	}
}
