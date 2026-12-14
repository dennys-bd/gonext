package generate

import (
	"context"
	"strings"
	"testing"
)

// anchorEdit loads root's example domain, runs the anchors of spec and
// returns the edited files by relative path.
func anchorEdit(t *testing.T, root string, spec ResourceEditSpec) (map[string]string, []SkippedFile, error) {
	t.Helper()
	load, err := loadDomain(context.Background(), root, "example", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	res, err := resolveResource(load, "product")
	if err != nil {
		t.Fatal(err)
	}
	spec.Domain, spec.Name = "example", "product"
	ops, err := validateEdit(spec, res.fields)
	if err != nil {
		t.Fatal(err)
	}
	run := newAnchorRun(load, res, ops)
	run.run()
	edits, skipped, err := run.result()
	if err != nil {
		return nil, nil, err
	}
	overlay, err := applyEdits(load, edits, nil)
	if err != nil {
		t.Fatalf("applyEdits: %v", err)
	}
	out := map[string]string{}
	for abs, data := range overlay {
		out[load.byAbs[abs].rel] = string(data)
	}
	return out, skipped, nil
}

const (
	relEntity = "backend/example/domain/product.go"
	relRepo   = "backend/example/internal/infrastructure/postgres/product_repository.go"
	relSvc    = "backend/example/internal/application/product_service.go"
	relPres   = "backend/example/internal/presentation/product.go"
	relMemT   = "backend/example/internal/infrastructure/memory/product_repository_test.go"
	relPgT    = "backend/example/internal/infrastructure/postgres/product_repository_test.go"
)

func assertContains(t *testing.T, files map[string]string, rel string, subs ...string) {
	t.Helper()
	for _, sub := range subs {
		if !strings.Contains(files[rel], sub) {
			t.Errorf("%s lacks %q:\n%s", rel, sub, files[rel])
		}
	}
}

func TestAnchors_Add(t *testing.T) {
	files, _, err := anchorEdit(t, editProject(t), ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, files, relEntity, "Sku       string\n\tCreatedAt time.Time")
	assertContains(t, files, relRepo, "Sku       string    `bun:\"sku\"`", "Sku:       product.Sku,", "Sku:       row.Sku,", `Column("title", "price", "sku", "updated_at")`)
	assertContains(t, files, relSvc, "Sku:       sku,")
	assertContains(t, files, relPres, "Sku   string `json:\"sku\" minLength:\"1\"`", "Sku       string    `json:\"sku\"`", "Sku:       product.Sku,")
	assertContains(t, files, relMemT, `Sku:       "demo",`, `Sku:       "demo-updated",`)
}

func TestAnchors_RemoveAndRetype(t *testing.T) {
	files, _, err := anchorEdit(t, editProject(t), ResourceEditSpec{
		Remove: []FieldRemove{{Name: "title"}},
		Retype: []FieldRetype{{Name: "price", Type: "int64"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{relEntity, relRepo, relPres} {
		// call-site arguments (in.Body.Title) belong to the later anchors
		if strings.Contains(files[rel], "Title ") || strings.Contains(files[rel], "Title:") {
			t.Errorf("%s still has Title:\n%s", rel, files[rel])
		}
	}
	assertContains(t, files, relEntity, "Price     int64")
	assertContains(t, files, relRepo, "Price     int64     `bun:\"price\"`", `Column("price", "updated_at")`)
	assertContains(t, files, relPres, "Price int64 `json:\"price\" format:\"int64\"`")
	assertContains(t, files, relMemT, "Price:     int64(42),", "Price:     int64(43),")
}

func TestAnchors_ToleratedDrift(t *testing.T) {
	root := editProject(t)
	rewriteFile(t, root, relPres, "func toProductItem(product domain.Product) productItem {\n\treturn productItem{\n\t\tID:        product.ID,\n\t\tTitle:     product.Title,\n\t\tPrice:     product.Price,\n\t\tCreatedAt: product.CreatedAt,\n\t\tUpdatedAt: product.UpdatedAt,",
		"func toProductItem(p domain.Product) productItem {\n\treturn productItem{\n\t\tID:        p.ID,\n\t\tTitle:     p.Title,\n\t\tPrice:     p.Price,\n\t\tCreatedAt: p.CreatedAt,\n\t\tUpdatedAt: p.UpdatedAt,")
	rewriteFile(t, root, relEntity, "type Product struct {", "type Product struct {\n\tNotes string // developer-owned\n")
	files, _, err := anchorEdit(t, root, ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, files, relPres, "Sku:       p.Sku,")
	assertContains(t, files, relEntity, "Notes string", "Sku       string")
}

func TestAnchors_ProductionMisses(t *testing.T) {
	tests := []struct {
		name, rel, old, new, wantErr string
	}{
		{
			name: "second row literal in a mapping", rel: relRepo,
			old: "func toProductRow(product domain.Product) productRow {\n\treturn productRow{",
			new: "func toProductRow(product domain.Product) productRow {\n\t_ = productRow{Title: product.Title}\n\treturn productRow{",
			wantErr: "cannot edit " + relRepo + ": two productRow literals in toProductRow",
		},
		{
			name: "two Column calls in Update", rel: relRepo,
			old: `.Column("title", "price", "updated_at")`, new: `.Column("title").Column("price", "updated_at")`,
			wantErr: "cannot edit " + relRepo + ": more than one Column call in ProductRepository.Update",
		},
		{
			name: "row literal without a source", rel: relRepo,
			old: "func toProductRow(", new: "func blankProductRow() productRow {\n\treturn productRow{Title: \"x\"}\n}\n\nfunc toProductRow(",
			wantErr: "cannot edit " + relRepo + ": cannot tell what to assign to Sku in blankProductRow",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := editProject(t)
			rewriteFile(t, root, tt.rel, tt.old, tt.new)
			_, _, err := anchorEdit(t, root, ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}})
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !strings.Contains(err.Error(), "make these edits by hand:") {
				t.Fatalf("err = %v, want it to contain %q and the hand edits", err, tt.wantErr)
			}
		})
	}
}
