package scaffold

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestValidateSlug_Valid(t *testing.T) {
	valid := []string{"app", "my-app", "app2", "a", "a-b-c-1-2-3"}
	for _, s := range valid {
		if err := ValidateSlug(s); err != nil {
			t.Errorf("ValidateSlug(%q): unexpected error: %v", s, err)
		}
	}
}

func TestValidateSlug_Empty(t *testing.T) {
	if err := ValidateSlug(""); !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("ValidateSlug(\"\"): expected ErrInvalidSlug, got %v", err)
	}
}

func TestValidateSlug_Uppercase(t *testing.T) {
	if err := ValidateSlug("MyApp"); !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("ValidateSlug(\"MyApp\"): expected ErrInvalidSlug, got %v", err)
	}
}

func TestValidateSlug_Spaces(t *testing.T) {
	if err := ValidateSlug("my app"); !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("ValidateSlug(\"my app\"): expected ErrInvalidSlug, got %v", err)
	}
}

func TestValidateSlug_Slash(t *testing.T) {
	if err := ValidateSlug("my/app"); !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("ValidateSlug(\"my/app\"): expected ErrInvalidSlug, got %v", err)
	}
}

func TestValidateSlug_LeadingDigit(t *testing.T) {
	if err := ValidateSlug("1app"); !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("ValidateSlug(\"1app\"): expected ErrInvalidSlug, got %v", err)
	}
}

func TestValidateSlug_LeadingHyphen(t *testing.T) {
	if err := ValidateSlug("-app"); !errors.Is(err, ErrInvalidSlug) {
		t.Fatalf("ValidateSlug(\"-app\"): expected ErrInvalidSlug, got %v", err)
	}
}

func TestValidateSlug_Reserved(t *testing.T) {
	for _, s := range []string{"log", "time", "main", "go", "all", "cmd", "std", "tool"} {
		err := ValidateSlug(s)
		want := `invalid slug: "` + s + `" is a name Go reserves: choose another`
		if !errors.Is(err, ErrInvalidSlug) || err.Error() != want {
			t.Errorf("ValidateSlug(%q) = %v, want %q", s, err, want)
		}
	}
	// Directories of the standard library that hold no package import fine.
	for _, s := range []string{"text", "index", "log-viewer"} {
		if err := ValidateSlug(s); err != nil {
			t.Errorf("ValidateSlug(%q): unexpected error: %v", s, err)
		}
	}
}

// TestValidateSlug_CoversStandardLibrary fails when a new Go version adds a
// package the reserved list does not know.
func TestValidateSlug_CoversStandardLibrary(t *testing.T) {
	out, err := exec.Command("go", "list", "std").Output()
	if err != nil {
		t.Fatalf("go list std: %v", err)
	}
	for _, pkg := range strings.Fields(string(out)) {
		if strings.Contains(pkg, "/") {
			continue
		}
		if err := ValidateSlug(pkg); err == nil {
			t.Errorf("ValidateSlug(%q) accepted a standard library package", pkg)
		}
	}
}
