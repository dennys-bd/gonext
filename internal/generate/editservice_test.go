package generate

import (
	"context"
	"strings"
	"testing"
)

// anchorOverlay runs the anchors of spec on root's example domain and
// returns the edited files keyed as packages.Config.Overlay wants them.
func anchorOverlay(t *testing.T, root string, spec ResourceEditSpec) (map[string][]byte, error) {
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
	edits, _, err := run.result()
	if err != nil {
		return nil, err
	}
	return applyEdits(load, edits, nil)
}

func TestService_AddAndRetypeCompile(t *testing.T) {
	root := editProject(t)
	spec := ResourceEditSpec{
		Add:    []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}, {Name: "due", Type: "time", Initial: "now", HasInitial: true}},
		Retype: []FieldRetype{{Name: "price", Type: "int64"}},
	}
	files, _, err := anchorEdit(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, files, relSvc,
		"CreateProduct(ctx context.Context, title string, price int64, sku string, due time.Time)",
		"UpdateProduct(ctx context.Context, id string, title string, price int64, sku string, due time.Time)")
	assertContains(t, files, relPres, "in.Body.Title, in.Body.Price, in.Body.Sku, in.Body.Due)")
	assertContains(t, files, "backend/example/internal/application/product_service_test.go",
		`svc.CreateProduct(ctx, "demo", int64(42), "demo", time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))`,
		`"demo-updated", int64(43), "demo-updated", time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC))`)
	overlay, err := anchorOverlay(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadDomain(context.Background(), root, "example", overlay, true); err != nil {
		t.Fatalf("edited domain does not type-check: %v", err)
	}
}

func TestService_Remove(t *testing.T) {
	files, _, err := anchorEdit(t, editProject(t), ResourceEditSpec{Remove: []FieldRemove{{Name: "title"}}})
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, files, relSvc, "CreateProduct(ctx context.Context, price int)", "UpdateProduct(ctx context.Context, id string, price int)")
	assertContains(t, files, relPres, "h.svc.CreateProduct(ctx, in.Body.Price)", "h.svc.UpdateProduct(ctx, in.ID, in.Body.Price)")
	assertContains(t, files, "backend/example/internal/application/product_service_test.go", "svc.CreateProduct(ctx, 42)")
}

func TestService_CallWithoutFieldArguments(t *testing.T) {
	root := editProject(t)
	rewriteFile(t, root, relPres, "\t\"net/http\"\n", "\t\"net/http\"\n\t\"strings\"\n")
	rewriteFile(t, root, relPres, "h.svc.CreateProduct(ctx, in.Body.Title, in.Body.Price)", "h.svc.CreateProduct(ctx, strings.TrimSpace(in.Body.Title), in.Body.Price+0)")
	_, _, err := anchorEdit(t, root, ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}})
	want := "cannot edit " + relPres + ": cannot tell what to pass for sku to CreateProduct in createProduct"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func TestService_ReplaceLastArgumentOfMultilineCall(t *testing.T) {
	root := editProject(t)
	rewriteFile(t, root, relPres, "h.svc.CreateProduct(ctx, in.Body.Title, in.Body.Price)", "h.svc.CreateProduct(ctx,\n\t\tin.Body.Title,\n\t\tin.Body.Price,\n\t)")
	spec := ResourceEditSpec{
		Add:    []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}},
		Remove: []FieldRemove{{Name: "price", DownInitial: "0", HasDownInitial: true}},
	}
	files, _, err := anchorEdit(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, files, relPres, "in.Body.Title, in.Body.Sku,\n")
	overlay, err := anchorOverlay(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadDomain(context.Background(), root, "example", overlay, true); err != nil {
		t.Fatalf("edited domain does not type-check: %v", err)
	}
}
