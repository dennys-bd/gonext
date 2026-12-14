package generate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConflict_FirstUnique(t *testing.T) {
	root := editProject(t)
	spec := ResourceEditSpec{Unique: [][]string{{"title"}}}
	files, _, err := anchorEdit(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, files, relEntity, `var ErrProductConflict = errors.New("example: product conflicts with an existing one")`)
	assertContains(t, files, relRepo,
		`"golden-app/backend/internal/database"`,
		"if database.IsUniqueViolation(err) {\n\t\t\treturn domain.ErrProductConflict\n\t\t}",
		"if database.IsUniqueViolation(err) {\n\t\t\treturn domain.Product{}, domain.ErrProductConflict\n\t\t}")
	assertContains(t, files, relPres, "httpx.Map(domain.ErrProductConflict, http.StatusConflict),")
	assertContains(t, files, relPgT, "func TestProductRepository_CreateConflict(t *testing.T) {", "errors.Is(err, domain.ErrProductConflict)")
	overlay, err := anchorOverlay(t, root, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadDomain(context.Background(), root, "example", overlay, true); err != nil {
		t.Fatalf("edited domain does not type-check: %v", err)
	}
}

func TestConflict_AlreadyWired(t *testing.T) {
	root := editProject(t)
	rewriteFile(t, root, relEntity, "var ErrProductNotFound", "var ErrProductConflict = errors.New(\"example: product conflicts with an existing one\")\n\nvar ErrProductNotFound")
	files, _, err := anchorEdit(t, root, ResourceEditSpec{Unique: [][]string{{"price"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Errorf("a second --unique edited Go files: %v", keysOf(files))
	}
}

func TestConflict_NoErrorsCall(t *testing.T) {
	root := editProject(t)
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPres)))
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(data), ".Errors(")
	end := strings.Index(string(data)[start:], "\n\t)") + start + len("\n\t)")
	reshaped := string(data[:start]) + string(data[end:])
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(relPres)), []byte(reshaped), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = anchorEdit(t, root, ResourceEditSpec{Unique: [][]string{{"title"}}})
	want := "cannot edit " + relPres + ": no Errors(...) call mapping ErrProductNotFound"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %q", err, want)
	}
}

func keysOf(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
