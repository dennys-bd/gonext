package generate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func brunoEditProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("testdata", "resource", "product-all", "docs"), filepath.Join(root, "docs"))
	return root
}

var productResource = resource{pascal: "Product", camel: "product", human: "product", table: "products"}

const bruDir = "docs/bruno/example/"

func TestEditBruno_Add(t *testing.T) {
	root := brunoEditProject(t)
	got, err := editBruno(root, "example", productResource, mustOps(t, ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}}), false)
	if err != nil {
		t.Fatal(err)
	}
	create := string(got.files[bruDir+"Create Product.bru"])
	for _, want := range []string{"    \"price\": 42,\n    \"sku\": \"demo\"\n  }", "expect(body.sku).to.equal(\"demo\");\n    expect(body.createdAt)"} {
		if !strings.Contains(create, want) {
			t.Errorf("Create Product.bru lacks %q:\n%s", want, create)
		}
	}
	update := string(got.files[bruDir+"Update Product.bru"])
	for _, want := range []string{`"sku": "demo-updated"`, "expect(body.sku).to.equal(\"demo-updated\");\n    expect(body.updatedAt)"} {
		if !strings.Contains(update, want) {
			t.Errorf("Update Product.bru lacks %q:\n%s", want, update)
		}
	}
	if _, touched := got.files[bruDir+"Create Product (Missing Field).bru"]; touched {
		t.Error("the empty-body request was edited")
	}
	if _, touched := got.files[bruDir+"Create Stub.bru"]; touched {
		t.Error("another resource's request was edited")
	}
}

func TestEditBruno_RenameRemoveRetype(t *testing.T) {
	root := brunoEditProject(t)
	ops := mustOps(t, ResourceEditSpec{Rename: []FieldRename{{Old: "title", New: "name"}}, Retype: []FieldRetype{{Name: "price", Type: "time"}}})
	got, err := editBruno(root, "example", productResource, ops, false)
	if err != nil {
		t.Fatal(err)
	}
	get := string(got.files[bruDir+"Get Product.bru"])
	if !strings.Contains(get, `expect(body.name).to.equal("demo");`) || !strings.Contains(get, `expect(Date.parse(body.price)).to.equal(Date.parse("2026-01-02T03:04:05Z"));`) {
		t.Errorf("Get Product.bru:\n%s", get)
	}
	create := string(got.files[bruDir+"Create Product.bru"])
	if !strings.Contains(create, "    \"name\": \"demo\",\n    \"price\": \"2026-01-02T03:04:05Z\"\n") {
		t.Errorf("Create Product.bru body:\n%s", create)
	}

	removed, err := editBruno(root, "example", productResource, mustOps(t, ResourceEditSpec{Remove: []FieldRemove{{Name: "price"}}}), false)
	if err != nil {
		t.Fatal(err)
	}
	update := string(removed.files[bruDir+"Update Product.bru"])
	if strings.Contains(update, "price") || !strings.Contains(update, "    \"title\": \"demo-updated\"\n  }") {
		t.Errorf("Update Product.bru:\n%s", update)
	}
}

func TestEditBruno_ReshapedBodyIsSkipped(t *testing.T) {
	root := brunoEditProject(t)
	p := filepath.Join(root, filepath.FromSlash(bruDir+"Create Product.bru"))
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	reshaped := strings.Replace(string(data), "  {\n    \"title\": \"demo\",\n    \"price\": 42\n  }", "  [{\"title\": \"demo\", \"price\": 42}]", 1)
	if err := os.WriteFile(p, []byte(reshaped), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := editBruno(root, "example", productResource, mustOps(t, ResourceEditSpec{Add: []FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}}}), false)
	if err != nil {
		t.Fatal(err)
	}
	want := SkippedFile{Path: bruDir + "Create Product.bru", Reason: "body:json is not a flat JSON object"}
	if len(got.skipped) != 1 || got.skipped[0] != want {
		t.Fatalf("skipped = %+v, want [%+v]", got.skipped, want)
	}
	if _, touched := got.files[want.Path]; touched {
		t.Error("a skipped request was edited")
	}
}

func TestEditBruno_Conflict(t *testing.T) {
	root := brunoEditProject(t)
	got, err := editBruno(root, "example", productResource, mustOps(t, ResourceEditSpec{Unique: [][]string{{"title"}}}), true)
	if err != nil {
		t.Fatal(err)
	}
	rel := bruDir + "Create Product (Conflict).bru"
	if len(got.created) != 1 || got.created[0] != rel {
		t.Fatalf("created = %v", got.created)
	}
	conflict := string(got.files[rel])
	for _, want := range []string{"name: Create Product (Conflict)", "seq: 16", "res.status: eq 409", `"title": "demo"`} {
		if !strings.Contains(conflict, want) {
			t.Errorf("conflict request lacks %q:\n%s", want, conflict)
		}
	}
	if strings.Contains(conflict, "tests {") || strings.Contains(conflict, "script:post-response") {
		t.Errorf("conflict request kept the happy path's scripts:\n%s", conflict)
	}
	seqs := map[string]string{"Create Product (Missing Field).bru": "seq: 17", "Logout (Example Teardown).bru": "seq: 25"}
	for name, want := range seqs {
		if !strings.Contains(string(got.files[bruDir+name]), want) {
			t.Errorf("%s not shifted to %s", name, want)
		}
	}
	if _, touched := got.files[bruDir+"Create Stub.bru"]; touched {
		t.Error("a request before the create happy path was renumbered")
	}
}
