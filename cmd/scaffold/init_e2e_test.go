package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/dennys-bd/gonext/internal/migrate"
)

// TestInit_E2E runs a real `gonext init` into a temp directory and asserts
// the generated project builds and installs its frontend dependencies. It
// hits the network, so it's opt-in only: run with GONEXT_E2E=1.
func TestInit_E2E(t *testing.T) {
	if os.Getenv("GONEXT_E2E") == "" {
		t.Skip("set GONEXT_E2E=1 to run the opt-in end-to-end scaffolding test")
	}

	dir := t.TempDir()
	dest := filepath.Join(dir, "e2e-app")

	if code := runInit([]string{"e2e-app", dest}); code != 0 {
		t.Fatalf("runInit: expected exit code 0, got %d", code)
	}

	buildCmd := exec.Command("go", "build", "./...")
	buildCmd.Dir = dest
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Errorf("go build ./... failed in generated project: %v\n%s", err, out)
	}

	// The only place the migration runner template gets compiled against
	// the pinned gonext library — `gonext migrate` itself never runs here
	// since there's no database, but `go vet` proves it still compiles.
	if err := migrate.Vet(context.Background(), dest); err != nil {
		t.Errorf("migrate.Vet failed in generated project: %v", err)
	}

	// Proves the `go get -tool` step landed the tool directive and
	// the committed wire_gen.go files are fresh — the only place this
	// runs, since it needs the real wire binary and go.mod.
	wireCmd := exec.Command("go", "tool", "wire", "diff", "./backend/...")
	wireCmd.Dir = dest
	if out, err := wireCmd.CombinedOutput(); err != nil {
		t.Errorf("go tool wire diff ./backend/... failed in generated project: %v\n%s", err, out)
	}

	pnpmCmd := exec.Command("pnpm", "install", "--frozen-lockfile")
	pnpmCmd.Dir = filepath.Join(dest, "frontend")
	if out, err := pnpmCmd.CombinedOutput(); err != nil {
		t.Errorf("pnpm install --frozen-lockfile failed in generated project: %v\n%s", err, out)
	}

	// The only place the generated TSX is actually compiled, linted and
	// run: gonext generate page against the real scaffolded contract,
	// then pnpm typecheck/lint/test in frontend/.
	t.Chdir(dest)
	if code := runGeneratePage([]string{"stubs/[id]", "get-stub"}); code != 0 {
		t.Fatalf("runGeneratePage(stubs/[id] get-stub): expected exit code 0, got %d", code)
	}
	if code := runGeneratePage([]string{"stubs/new", "create-stub"}); code != 0 {
		t.Fatalf("runGeneratePage(stubs/new create-stub): expected exit code 0, got %d", code)
	}

	for _, script := range []string{"typecheck", "lint", "test"} {
		cmd := exec.Command("pnpm", script)
		cmd.Dir = filepath.Join(dest, "frontend")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("pnpm %s failed against the generated page: %v\n%s", script, err, out)
		}
	}

	// The only place the generated resource slice is actually compiled,
	// vetted, linted, tested and checked against the refreshed contract.
	if code := runResourceCreate([]string{"example", "product", "title:string", "price:int", "--ops", "create,get,list,update,delete"}); code != 0 {
		t.Fatalf("runResourceCreate(example product title:string price:int): expected exit code 0, got %d", code)
	}

	if code := runResourceEdit([]string{"example", "product", "--add", "sku:string=unknown", "--rename", "title=name", "--retype", "price:int64", "--unique", "sku", "--index", "name"}); code != 0 {
		t.Fatalf("runResourceEdit(example product --add sku:string=unknown --rename title=name --retype price:int64 --unique sku --index name): expected exit code 0, got %d", code)
	}

	backendDir := filepath.Join(dest, "backend")

	vetCmd := exec.Command("go", "vet", "./...")
	vetCmd.Dir = backendDir
	if out, err := vetCmd.CombinedOutput(); err != nil {
		t.Errorf("go vet ./... failed against the generated resource: %v\n%s", err, out)
	}

	testCmd := exec.Command("go", "test", "./...")
	testCmd.Dir = backendDir
	if out, err := testCmd.CombinedOutput(); err != nil {
		t.Errorf("go test ./... failed against the generated resource: %v\n%s", err, out)
	}

	if _, err := exec.LookPath("golangci-lint"); err != nil {
		t.Logf("golangci-lint not found on PATH, skipping lint step")
	} else {
		lintCmd := exec.Command("golangci-lint", "run")
		lintCmd.Dir = backendDir
		if out, err := lintCmd.CombinedOutput(); err != nil {
			t.Errorf("golangci-lint run failed against the generated resource: %v\n%s", err, out)
		}
	}

	if code := runOpenAPI([]string{"--check"}); code != 0 {
		t.Fatalf("runOpenAPI(--check): expected exit code 0, got %d", code)
	}
}
