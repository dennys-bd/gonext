package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoot_AcceptsDirWithConfig(t *testing.T) {
	for _, hasGoMod := range []bool{true, false} {
		dir := t.TempDir()
		writeConfig(t, dir)
		if hasGoMod {
			writeGoMod(t, dir, "example.com/foo")
		}

		root, err := Root(dir)
		if err != nil {
			t.Fatalf("Root (go.mod: %v): unexpected error: %v", hasGoMod, err)
		}
		if root != dir {
			t.Errorf("Root (go.mod: %v): got %q, want %q", hasGoMod, root, dir)
		}
	}
}

// TestRoot_RejectsSubdirectory pins the decision that subcommands run
// from the project root: a gonext.go in an ancestor is not enough.
func TestRoot_RejectsSubdirectory(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, root)
	nested := filepath.Join(root, "backend", "users")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("creating nested dir: %v", err)
	}

	if _, err := Root(nested); err == nil {
		t.Errorf("Root: expected error from a subdirectory, got nil")
	}
}

func TestRoot_RejectsPlainGoModule(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "example.com/foo")

	_, err := Root(dir)

	want := "no gonext.go in " + dir + ": not a gonext project (run gonext from the project root)"
	if err == nil || err.Error() != want {
		t.Errorf("Root: got error %v, want %q", err, want)
	}
}

func TestRoot_RejectsGonextYAML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gonext.yaml"), []byte("database: postgres\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Root(dir); err == nil {
		t.Error("Root: expected error for a directory holding only gonext.yaml, got nil")
	}
}

func TestModulePath_ParsesModuleLine(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "example.com/foo")

	got, err := ModulePath(dir)
	if err != nil {
		t.Fatalf("ModulePath: unexpected error: %v", err)
	}
	if got != "example.com/foo" {
		t.Errorf("ModulePath: got %q, want %q", got, "example.com/foo")
	}
}

func TestModulePath_ErrorsOnMissingGoMod(t *testing.T) {
	dir := t.TempDir()
	if _, err := ModulePath(dir); err == nil {
		t.Errorf("ModulePath: expected error when go.mod missing, got nil")
	}
}

func writeGoMod(t *testing.T, dir, modulePath string) {
	t.Helper()
	content := "module " + modulePath + "\n\ngo 1.26\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
}

func writeConfig(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte("package settings\n"), 0o644); err != nil {
		t.Fatalf("writing %s: %v", ConfigFile, err)
	}
}
