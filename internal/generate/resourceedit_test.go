package generate

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var updateEdit = flag.Bool("update-edit", false, "rewrite testdata/resource-edit golden files")

func TestEditResource_Golden(t *testing.T) {
	root := editProject(t)
	spec := ResourceEditSpec{Domain: "example", Name: "product",
		Add:    []FieldAdd{{Name: "sku", Type: "string", Initial: "unknown", HasInitial: true}},
		Rename: []FieldRename{{Old: "title", New: "name"}},
		Retype: []FieldRetype{{Name: "price", Type: "int64"}},
		Unique: [][]string{{"sku"}},
		Index:  [][]string{{"name"}},
	}
	got, err := EditResource(context.Background(), root, spec)
	if err != nil {
		t.Fatalf("EditResource: %v", err)
	}
	if len(got.Skipped) != 0 {
		t.Errorf("skipped = %+v", got.Skipped)
	}
	wantNotes := []string{
		`go build ./... — uses of price outside the generated shape may need the new type`,
		`pnpm typecheck in frontend/ — the JSON field "title" is now "name"`,
	}
	if strings.Join(got.Notes, "\n") != strings.Join(wantNotes, "\n") {
		t.Errorf("notes = %q, want %q", got.Notes, wantNotes)
	}
	written := slices.Concat(got.Created, got.Updated)
	if !slices.Contains(got.Created, "backend/example/migrations/0003_edit_products.go") || !slices.Contains(got.Created, "docs/bruno/example/Create Product (Conflict).bru") {
		t.Errorf("created = %v", got.Created)
	}
	golden := filepath.Join("testdata", "resource-edit", "multi")
	for _, rel := range written {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(golden, filepath.FromSlash(rel))
		if *updateEdit {
			if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(want, data, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		wantData, err := os.ReadFile(want)
		if err != nil {
			t.Fatalf("reading golden %s: %v (run with -update-edit)", rel, err)
		}
		if !bytes.Equal(data, wantData) {
			t.Errorf("%s differs from its golden\n--- want\n%s\n--- got\n%s", rel, wantData, data)
		}
	}
	if _, err := loadDomain(context.Background(), root, "example", nil, true); err != nil {
		t.Fatalf("edited project does not type-check: %v", err)
	}
}

func TestEditResource_AddSku(t *testing.T) {
	root := editProject(t)
	got, err := EditResource(context.Background(), root, ResourceEditSpec{Domain: "example", Name: "product",
		Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "unknown", HasInitial: true}}})
	if err != nil {
		t.Fatalf("EditResource: %v", err)
	}
	if strings.Join(got.Created, ",") != "backend/example/migrations/0003_add_sku_to_products.go" {
		t.Errorf("created = %v", got.Created)
	}
	for _, rel := range []string{relEntity, relRepo, relSvc, relPres, relPgT, relSvcT, relMemT, relPresT, "docs/bruno/example/Create Product.bru", "docs/bruno/example/Update Product.bru"} {
		if !slices.Contains(got.Updated, rel) {
			t.Errorf("updated lacks %s: %v", rel, got.Updated)
		}
	}
	if len(got.Notes) != 0 {
		t.Errorf("notes = %v", got.Notes)
	}
}

func TestEditResource_UniqueTwice(t *testing.T) {
	root := editProject(t)
	ctx := context.Background()
	first, err := EditResource(ctx, root, ResourceEditSpec{Domain: "example", Name: "product", Unique: [][]string{{"title"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(first.Created, "docs/bruno/example/Create Product (Conflict).bru") || !slices.Contains(first.Updated, relEntity) {
		t.Errorf("first run: created %v, updated %v", first.Created, first.Updated)
	}
	second, err := EditResource(ctx, root, ResourceEditSpec{Domain: "example", Name: "product", Unique: [][]string{{"price"}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(second.Created, ",") != "backend/example/migrations/0004_add_unique_to_products.go" || len(second.Updated) != 0 {
		t.Errorf("second run: created %v, updated %v", second.Created, second.Updated)
	}
}

func TestEditResource_NarrowedOps(t *testing.T) {
	root := editProject(t)
	if _, err := Resource(root, ResourceSpec{Domain: "example", Name: "widget", Fields: []string{"label:string"}, Ops: []string{"get", "list"}}); err != nil {
		t.Fatalf("Resource: %v", err)
	}
	got, err := EditResource(context.Background(), root, ResourceEditSpec{Domain: "example", Name: "widget",
		Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}})
	if err != nil {
		t.Fatalf("EditResource on a get/list resource: %v", err)
	}
	if !slices.Contains(got.Updated, "backend/example/internal/presentation/widget.go") {
		t.Errorf("updated = %v", got.Updated)
	}
	if _, err := loadDomain(context.Background(), root, "example", nil, true); err != nil {
		t.Fatalf("edited project does not type-check: %v", err)
	}
}

func TestEditResource_RefusesWithoutWriting(t *testing.T) {
	tests := []struct {
		name    string
		reshape func(t *testing.T, root string)
		spec    ResourceEditSpec
		wantErr string
	}{
		{
			name: "domain does not compile",
			reshape: func(t *testing.T, root string) {
				rewriteFile(t, root, relSvc, "func (s *ProductService) DeleteProduct", "var broken int = \"x\"\n\nfunc (s *ProductService) DeleteProduct")
			},
			spec:    ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}},
			wantErr: "backend/example does not compile; fix it before editing:",
		},
		{
			name:    "missing initial value",
			spec:    ResourceEditSpec{Add: []FieldAdd{{Name: "qty", Type: "int"}}},
			wantErr: "--add qty: an initial value for existing rows is required (use qty:int=<value>)",
		},
		{
			name: "production anchor missing",
			reshape: func(t *testing.T, root string) {
				rewriteFile(t, root, relRepo, `.Column("title", "price", "updated_at")`, `.Column("title").Column("price", "updated_at")`)
			},
			spec:    ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}},
			wantErr: "cannot edit " + relRepo,
		},
		{
			name: "row renamed by hand",
			reshape: func(t *testing.T, root string) {
				p := filepath.Join(root, filepath.FromSlash(relRepo))
				data, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(strings.ReplaceAll(string(data), "productRow", "productRecord")), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			spec:    ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}},
			wantErr: "cannot edit " + relRepo + ": no productRow struct\nmake these edits by hand:\n\tadd sku string to every layer of product",
		},
		{
			name:    "unknown resource",
			spec:    ResourceEditSpec{Index: [][]string{{"title"}}, Name: "widget"},
			wantErr: "no resource widget in backend/example/domain",
		},
		{
			name: "removed field still used in production",
			reshape: func(t *testing.T, root string) {
				rewriteFile(t, root, relSvc, "func (s *ProductService) DeleteProduct", "func describeProduct(p domain.Product) int { return p.Price }\n\nfunc (s *ProductService) DeleteProduct")
			},
			spec:    ResourceEditSpec{Remove: []FieldRemove{{Name: "price", DownInitial: "0", HasDownInitial: true}}},
			wantErr: "the edit would leave backend/example not compiling; nothing was written:",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := editProject(t)
			if tt.reshape != nil {
				tt.reshape(t, root)
			}
			before := snapshot(t, root, "backend/example", "docs/bruno/example")
			tt.spec.Domain = "example"
			if tt.spec.Name == "" {
				tt.spec.Name = "product"
			}
			_, err := EditResource(context.Background(), root, tt.spec)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.wantErr)
			}
			after := snapshot(t, root, "backend/example", "docs/bruno/example")
			if len(after) != len(before) {
				t.Fatalf("files changed: %d before, %d after", len(before), len(after))
			}
			for rel, data := range before {
				if !bytes.Equal(after[rel], data) {
					t.Errorf("%s changed", rel)
				}
			}
		})
	}
}

func TestEditResource_AdjacentRemovals(t *testing.T) {
	tests := []struct {
		name        string
		spec        ResourceEditSpec
		wantSkipped []string
	}{
		{
			// The repository tests' "updated" checks compare only Title and
			// Price, so losing both leaves nothing to check: those skip.
			name:        "remove the last two fields",
			wantSkipped: []string{relMemT, relPgT},
			spec: ResourceEditSpec{Remove: []FieldRemove{
				{Name: "title", DownInitial: "x", HasDownInitial: true},
				{Name: "price", DownInitial: "0", HasDownInitial: true},
			}},
		},
		{
			name: "replace the last field",
			spec: ResourceEditSpec{
				Add:    []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}},
				Remove: []FieldRemove{{Name: "price", DownInitial: "0", HasDownInitial: true}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := editProject(t)
			tt.spec.Domain, tt.spec.Name = "example", "product"
			got, err := EditResource(context.Background(), root, tt.spec)
			if err != nil {
				t.Fatalf("EditResource: %v", err)
			}
			var skipped []string
			for _, s := range got.Skipped {
				skipped = append(skipped, s.Path)
			}
			if !slices.Equal(skipped, tt.wantSkipped) {
				t.Fatalf("skipped = %+v, want %v", got.Skipped, tt.wantSkipped)
			}
			if len(skipped) > 0 {
				return
			}
			if _, err := loadDomain(context.Background(), root, "example", nil, true); err != nil {
				t.Errorf("edited domain, tests included, does not type-check: %v", err)
			}
		})
	}
}
