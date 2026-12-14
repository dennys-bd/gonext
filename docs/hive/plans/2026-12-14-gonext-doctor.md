# gonext doctor Implementation Plan

> **For agentic workers:** implement this plan task by task. Steps use checkbox (`- [ ]`) syntax for tracking; every task ends with `make test` green and a commit.

**Goal:** Add a CLI-native `gonext doctor` subcommand that checks a generated project's setup and guardrail coherence and prints a pass/fail list with a fix hint per failure.

**Architecture:** A new `internal/doctor` package holds a flat, ordered list of `Check{Name, Fix, Run}` values and a `RunAll` that runs every check without stopping. `cmd/scaffold/doctor.go` resolves the project root, runs the list and prints the report; the exit code is 1 when any check failed. The scaffolded `Makefile` gains `make doctor` (`mise exec -- gonext doctor`) so the CLI gets mise's environment from its caller and never touches mise itself.

**Tech Stack:** Go 1.26 stdlib (`regexp`, `bufio`, `os/exec`, `io/fs`), pgx v5 (already a direct dependency in `go.mod`), the existing `internal/generate`, `internal/openapi`, `internal/project` and `internal/scaffold` packages.

**Spec:** docs/hive/specs/2026-12-14-gonext-doctor-design.md

**Issue:** #57

## Global Constraints

- Test command: `make test` (`go build`, `go vet` and `go test -race` over `./auth/... ./cmd/... ./core/... ./dbmigrate/... ./internal/... .`).
- The CLI never runs, looks up or parses mise beyond reading `mise.toml` `[tools]` pins as text.
- Subcommands run from the project root only: use `project.Root(cwd)`, never walk up.
- Never run a bare `go mod tidy` at the repo root. `github.com/jackc/pgx/v5` is already required in `go.mod` and present in `go.sum`, so no module change is needed.
- Doc comments: exported identifiers get one sentence starting with the name (a second only for something the caller must know); unexported identifiers get none unless the why is non-obvious.
- No new dependencies. No `--json`, no flags: any argument prints `usage: gonext doctor` to stderr and exits 1.
- Database ping timeout is the named constant `dbPingTimeout = 3 * time.Second`.
- `templates/` and `golden/` must stay byte-identical apart from the files `TestCopy_GoldenSnapshot` excludes; a `templates/` edit is mirrored into `golden/` in the same task.
- Commit messages: `<type>: <description>` (feat, fix, refactor, docs, test, chore).

## File map

| File | Change |
|---|---|
| `internal/doctor/doctor.go` | new — `Check`, `Result`, `RunAll`, `Checks` (Task 1); `Checks` grows in Tasks 2–6 |
| `internal/doctor/doctor_test.go` | new — `RunAll` and `Checks` order tests (Task 1, updated in Tasks 2–6) |
| `cmd/scaffold/doctor.go` | new — `runDoctor`, `printReport` (Task 1) |
| `cmd/scaffold/doctor_test.go` | new — report and argument tests (Task 1) |
| `cmd/scaffold/main.go` | modified — `doctor` dispatch and usage line (Task 1) |
| `internal/scaffold/agents.go` | modified — `AgentPointerFiles` (Task 2) |
| `internal/scaffold/agents_pointer_test.go` | new — `AgentPointerFiles` test (Task 2) |
| `internal/doctor/files.go` | new — agent files and make targets checks (Task 2) |
| `internal/doctor/files_test.go` | new (Task 2) |
| `internal/doctor/env.go` | new — `runFunc`, git hooks and toolchain checks (Task 3), database check (Task 4) |
| `internal/doctor/env_test.go` | new (Task 3, extended in Task 4) |
| `internal/doctor/generated.go` | new — generated code check (Task 5) |
| `internal/doctor/generated_test.go` | new (Task 5) |
| `internal/doctor/bruno.go` | new — Bruno coverage check (Task 6) |
| `internal/doctor/bruno_test.go` | new (Task 6) |
| `templates/Makefile`, `golden/Makefile` | modified — `doctor` target (Task 7) |
| `templates/AGENTS.md`, `golden/AGENTS.md` | modified — one paragraph pointing at `make doctor` (Task 7) |

## Index

| Task | Files | Lines | Risk |
|---|---|---|---|
| [Task 1: Doctor command and check runner](#task-1-doctor-command-and-check-runner) | `internal/doctor/doctor.go`, `cmd/scaffold/doctor.go`, `cmd/scaffold/main.go` | ~70 | Low |
| [Task 2: Agent files and make targets checks](#task-2-agent-files-and-make-targets-checks) | `internal/scaffold/agents.go`, `internal/doctor/files.go`, `internal/doctor/doctor.go` | ~110 | Low |
| [Task 3: Git hooks and toolchain versions checks](#task-3-git-hooks-and-toolchain-versions-checks) | `internal/doctor/env.go`, `internal/doctor/doctor.go` | ~120 | Low |
| [Task 4: Database check](#task-4-database-check) | `internal/doctor/env.go`, `internal/doctor/doctor.go` | ~30 | Low |
| [Task 5: Generated code check](#task-5-generated-code-check) | `internal/doctor/generated.go`, `internal/doctor/doctor.go` | ~20 | Low |
| [Task 6: Bruno coverage check](#task-6-bruno-coverage-check) | `internal/doctor/bruno.go`, `internal/doctor/doctor.go` | ~100 | Medium |
| [Task 7: make doctor in the scaffolded project](#task-7-make-doctor-in-the-scaffolded-project) | `templates/Makefile`, `templates/AGENTS.md`, `golden/Makefile`, `golden/AGENTS.md` | ~6 | Medium |

## Tasks

### Task 1: Doctor command and check runner

<details>
<summary>Task 1: Doctor command and check runner</summary>

**Files:**
- Create: `internal/doctor/doctor.go`
- Create: `internal/doctor/doctor_test.go`
- Create: `cmd/scaffold/doctor.go`
- Create: `cmd/scaffold/doctor_test.go`
- Modify: `cmd/scaffold/main.go:15-44` (switch and `usage`)

**Interfaces:**
- Consumes: `project.Root(dir string) (string, error)` from `internal/project`.
- Produces:
  - `type doctor.Check struct { Name, Fix string; Run func(ctx context.Context, root string) error }`
  - `type doctor.Result struct { Check Check; Err error }`
  - `func doctor.Checks() []Check` — empty in this task; Tasks 2–6 add checks so that the final order is `agent files`, `make targets`, `git hooks`, `generated code`, `database`, `toolchain versions`, `bruno coverage`.
  - `func doctor.RunAll(ctx context.Context, root string, checks []Check) []Result`
  - `func runDoctor(args []string) int` and `func printReport(w io.Writer, results []doctor.Result) int` in `cmd/scaffold`.

- [ ] **Step 1: Write the failing tests**

`internal/doctor/doctor_test.go`:

```go
package doctor

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestRunAll_RunsEveryCheckInOrder(t *testing.T) {
	var ran []string
	mk := func(name string, err error) Check {
		return Check{Name: name, Run: func(context.Context, string) error {
			ran = append(ran, name)
			return err
		}}
	}
	boom := errors.New("boom")
	checks := []Check{mk("a", nil), mk("b", boom), mk("c", nil)}

	results := RunAll(context.Background(), t.TempDir(), checks)

	if want := []string{"a", "b", "c"}; !slices.Equal(ran, want) {
		t.Fatalf("ran = %v, want %v", ran, want)
	}
	if len(results) != 3 || results[0].Err != nil || !errors.Is(results[1].Err, boom) || results[2].Err != nil {
		t.Fatalf("results = %+v, want [nil boom nil]", results)
	}
	if results[1].Check.Name != "b" {
		t.Errorf("results[1].Check.Name = %q, want %q", results[1].Check.Name, "b")
	}
}

func checkNames() []string {
	var names []string
	for _, c := range Checks() {
		names = append(names, c.Name)
	}
	return names
}

func TestChecks_Order(t *testing.T) {
	var want []string
	if got := checkNames(); !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}
```

`cmd/scaffold/doctor_test.go`:

```go
package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/dennys-bd/gonext/internal/doctor"
)

func TestRunDoctor_RejectsArgs(t *testing.T) {
	if got := runDoctor([]string{"extra"}); got != 1 {
		t.Errorf("runDoctor([extra]) = %d, want 1", got)
	}
}

func TestRunDoctor_OutsideProjectRoot(t *testing.T) {
	t.Chdir(t.TempDir())
	if got := runDoctor(nil); got != 1 {
		t.Errorf("runDoctor(nil) outside a project = %d, want 1", got)
	}
}

func TestPrintReport(t *testing.T) {
	results := []doctor.Result{
		{Check: doctor.Check{Name: "git hooks", Fix: "make hooks-install"}},
		{Check: doctor.Check{Name: "database", Fix: "make db-up"}, Err: errors.New("DATABASE_URL is not set")},
	}
	var buf bytes.Buffer

	failed := printReport(&buf, results)

	want := "ok   git hooks\n" +
		"FAIL database: DATABASE_URL is not set\n" +
		"     fix: make db-up\n" +
		"1 of 2 checks failed\n"
	if got := buf.String(); got != want {
		t.Errorf("printReport output =\n%s\nwant\n%s", got, want)
	}
	if failed != 1 {
		t.Errorf("printReport failed = %d, want 1", failed)
	}
}

func TestPrintReport_AllPassNoSummary(t *testing.T) {
	var buf bytes.Buffer
	failed := printReport(&buf, []doctor.Result{{Check: doctor.Check{Name: "agent files"}}})
	if got, want := buf.String(), "ok   agent files\n"; got != want {
		t.Errorf("printReport output = %q, want %q", got, want)
	}
	if failed != 0 {
		t.Errorf("printReport failed = %d, want 0", failed)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `make test`
Expected: FAIL — build error: `internal/doctor` has no non-test Go files / `undefined: runDoctor`.

- [ ] **Step 3: Write minimal implementation**

`internal/doctor/doctor.go`:

```go
// Package doctor checks that a generated project's setup still matches
// the guardrails gonext scaffolded into it.
package doctor

import "context"

// Check is one setup or guardrail verification run against a project root.
type Check struct {
	Name string
	Fix  string
	Run  func(ctx context.Context, root string) error
}

// Result is the outcome of one Check; Err is nil when it passed.
type Result struct {
	Check Check
	Err   error
}

// Checks returns the checks gonext doctor runs, in output order.
func Checks() []Check {
	return []Check{}
}

// RunAll runs every check against root without stopping at a failure.
func RunAll(ctx context.Context, root string, checks []Check) []Result {
	results := make([]Result, 0, len(checks))
	for _, c := range checks {
		results = append(results, Result{Check: c, Err: c.Run(ctx, root)})
	}
	return results
}
```

`cmd/scaffold/doctor.go`:

```go
package main

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/dennys-bd/gonext/internal/doctor"
	"github.com/dennys-bd/gonext/internal/project"
)

const doctorUsage = "usage: gonext doctor"

// reportIndent aligns a failure's continuation lines under its name.
const reportIndent = "     "

// runDoctor implements `gonext doctor` for the generated project in the
// current directory, returning 1 when any check failed.
func runDoctor(args []string) int {
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, doctorUsage)
		return 1
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	root, err := project.Root(cwd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	results := doctor.RunAll(context.Background(), root, doctor.Checks())
	if printReport(os.Stdout, results) > 0 {
		return 1
	}
	return 0
}

// printReport writes one line per result to w, a fix hint under each
// failure and a summary when any failed, and returns the failure count.
func printReport(w io.Writer, results []doctor.Result) int {
	failed := 0
	for _, r := range results {
		if r.Err == nil {
			fmt.Fprintf(w, "ok   %s\n", r.Check.Name)
			continue
		}
		failed++
		detail := strings.ReplaceAll(r.Err.Error(), "\n", "\n"+reportIndent)
		fmt.Fprintf(w, "FAIL %s: %s\n", r.Check.Name, detail)
		fmt.Fprintf(w, "%sfix: %s\n", reportIndent, r.Check.Fix)
	}
	if failed > 0 {
		fmt.Fprintf(w, "%d of %d checks failed\n", failed, len(results))
	}
	return failed
}
```

`cmd/scaffold/main.go` — in the `switch os.Args[1]`, after the `case "routes":` arm, add:

```go
	case "doctor":
		os.Exit(runDoctor(os.Args[2:]))
```

and at the end of `usage()`, after the `gonext routes` line, add:

```go
	fmt.Fprintln(os.Stderr, "       gonext doctor")
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `make test`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/doctor/doctor.go internal/doctor/doctor_test.go cmd/scaffold/doctor.go cmd/scaffold/doctor_test.go cmd/scaffold/main.go
git commit -m "feat: gonext doctor command and check runner"
```

</details>

### Task 2: Agent files and make targets checks

<details>
<summary>Task 2: Agent files and make targets checks</summary>

**Files:**
- Modify: `internal/scaffold/agents.go` (add `agentPointerFiles` and `AgentPointerFiles` after `agentPaths`)
- Create: `internal/scaffold/agents_pointer_test.go`
- Create: `internal/doctor/files.go`
- Create: `internal/doctor/files_test.go`
- Modify: `internal/doctor/doctor.go` (`Checks`)
- Modify: `internal/doctor/doctor_test.go` (`TestChecks_Order`)

**Interfaces:**
- Consumes: `doctor.Check` (Task 1).
- Produces:
  - `func scaffold.AgentPointerFiles() []string` — returns `[".cursor/rules/gonext.mdc", ".github/copilot-instructions.md", "CLAUDE.md", "GEMINI.md"]`, a fresh slice each call.
  - `func checkAgentFiles(ctx context.Context, root string) error`, `func checkMakeTargets(ctx context.Context, root string) error` in `internal/doctor`.
  - Test helpers in `internal/doctor/files_test.go`, reused by Tasks 3, 4, 5 and 6: `func writeFile(t *testing.T, root, rel, content string)` and `func assertErr(t *testing.T, err error, want string)` (empty `want` means no error expected).

- [ ] **Step 1: Write the failing tests**

`internal/scaffold/agents_pointer_test.go`:

```go
package scaffold

import (
	"slices"
	"testing"
)

func TestAgentPointerFiles(t *testing.T) {
	want := []string{".cursor/rules/gonext.mdc", ".github/copilot-instructions.md", "CLAUDE.md", "GEMINI.md"}
	got := AgentPointerFiles()
	if !slices.Equal(got, want) {
		t.Fatalf("AgentPointerFiles() = %v, want %v", got, want)
	}
	got[0] = "mutated"
	if AgentPointerFiles()[0] != want[0] {
		t.Error("AgentPointerFiles() returned a slice aliasing package state")
	}
}
```

`internal/doctor/files_test.go`:

```go
package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertErr(t *testing.T, err error, want string) {
	t.Helper()
	if want == "" {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to contain %q", err, want)
	}
}

func TestCheckAgentFiles(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{
			name:  "agents doc and pointers that mention it",
			files: map[string]string{"AGENTS.md": "# app", "CLAUDE.md": "see `AGENTS.md`", ".cursor/rules/gonext.mdc": "read AGENTS.md"},
		},
		{
			name:  "absent pointer files are ignored",
			files: map[string]string{"AGENTS.md": "# app"},
		},
		{
			name:    "missing agents doc",
			files:   map[string]string{"CLAUDE.md": "see AGENTS.md"},
			wantErr: "AGENTS.md is missing",
		},
		{
			name:    "orphan pointer",
			files:   map[string]string{"AGENTS.md": "# app", "GEMINI.md": "nothing here"},
			wantErr: "GEMINI.md",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range tt.files {
				writeFile(t, root, rel, content)
			}
			assertErr(t, checkAgentFiles(context.Background(), root), tt.wantErr)
		})
	}
}

func TestCheckMakeTargets(t *testing.T) {
	makefile := ".PHONY: test lint\n\ntest: export MISE_ENV = test\ntest: ## run tests\n\tgo test ./...\n\nlint: ## lint\n\tgolangci-lint run\n"
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{
			name: "every cited target exists",
			files: map[string]string{
				"Makefile":                 makefile,
				"AGENTS.md":                "Run `make test` before you commit; make sure it passes.",
				"lefthook.yml":             "pre-commit:\n  commands:\n    go-lint:\n      run: make lint\n    fmt:\n      run: mise exec -- gofmt -l -w {staged_files}\n",
				".github/workflows/ci.yml": "jobs:\n  b:\n    steps:\n      - run: make test\n",
			},
		},
		{
			name:  "absent citing files are tolerated",
			files: map[string]string{"Makefile": makefile},
		},
		{
			name:    "missing makefile",
			files:   map[string]string{"AGENTS.md": "`make test`"},
			wantErr: "reading Makefile",
		},
		{
			name: "target cited by lefthook is missing",
			files: map[string]string{
				"Makefile":     makefile,
				"lefthook.yml": "      run: make vulncheck\n",
			},
			wantErr: "vulncheck (cited by lefthook.yml)",
		},
		{
			name: "target cited by a workflow is missing",
			files: map[string]string{
				"Makefile":                 makefile,
				".github/workflows/ci.yml": "      - run: make build\n",
			},
			wantErr: "build (cited by .github/workflows/ci.yml)",
		},
		{
			name: "target cited by AGENTS.md is missing",
			files: map[string]string{
				"Makefile":  makefile,
				"AGENTS.md": "`make smoke` is the smoke test",
			},
			wantErr: "smoke (cited by AGENTS.md)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range tt.files {
				writeFile(t, root, rel, content)
			}
			assertErr(t, checkMakeTargets(context.Background(), root), tt.wantErr)
		})
	}
}
```

In `internal/doctor/doctor_test.go`, replace `TestChecks_Order` with:

```go
func TestChecks_Order(t *testing.T) {
	want := []string{"agent files", "make targets"}
	if got := checkNames(); !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `make test`
Expected: FAIL — `undefined: AgentPointerFiles`, `undefined: checkAgentFiles`, `undefined: checkMakeTargets`.

- [ ] **Step 3: Write minimal implementation**

`internal/scaffold/agents.go` — add `"slices"` to the imports and, right after the `agentPaths` map, add:

```go
// agentPointerFiles are hardcoded rather than derived from agentPaths,
// which lists directories (.claude, .cursor) rather than the files in them.
var agentPointerFiles = []string{
	".cursor/rules/gonext.mdc",
	".github/copilot-instructions.md",
	"CLAUDE.md",
	"GEMINI.md",
}

// AgentPointerFiles returns the project-relative paths of the agent
// instruction files that point at AGENTS.md, sorted.
func AgentPointerFiles() []string {
	return slices.Clone(agentPointerFiles)
}
```

`internal/doctor/files.go`:

```go
package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dennys-bd/gonext/internal/scaffold"
)

const agentsDoc = "AGENTS.md"

var (
	backtickMakeRE = regexp.MustCompile("`make ([A-Za-z0-9_-]+)`")
	runMakeRE      = regexp.MustCompile(`(?m)^\s*(?:-\s*)?run:\s*make ([A-Za-z0-9_-]+)`)
	makeTargetRE   = regexp.MustCompile(`(?m)^([A-Za-z0-9_-]+):`)
)

type citingFile struct {
	path string
	re   *regexp.Regexp
}

func checkAgentFiles(_ context.Context, root string) error {
	if _, err := os.Stat(filepath.Join(root, agentsDoc)); err != nil {
		return fmt.Errorf("%s is missing", agentsDoc)
	}
	var orphans []string
	for _, rel := range scaffold.AgentPointerFiles() {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", rel, err)
		}
		if !bytes.Contains(data, []byte(agentsDoc)) {
			orphans = append(orphans, rel)
		}
	}
	if len(orphans) > 0 {
		return fmt.Errorf("%s do not mention %s", strings.Join(orphans, ", "), agentsDoc)
	}
	return nil
}

func checkMakeTargets(_ context.Context, root string) error {
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return fmt.Errorf("reading Makefile: %w", err)
	}
	defined := map[string]bool{}
	for _, m := range makeTargetRE.FindAllSubmatch(makefile, -1) {
		defined[string(m[1])] = true
	}

	sources, err := citingFiles(root)
	if err != nil {
		return err
	}
	var missing []string
	seen := map[string]bool{}
	for _, src := range sources {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(src.path)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", src.path, err)
		}
		for _, m := range src.re.FindAllSubmatch(data, -1) {
			entry := fmt.Sprintf("%s (cited by %s)", m[1], src.path)
			if defined[string(m[1])] || seen[entry] {
				continue
			}
			seen[entry] = true
			missing = append(missing, entry)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("Makefile has no target %s", strings.Join(missing, ", "))
	}
	return nil
}

func citingFiles(root string) ([]citingFile, error) {
	files := []citingFile{{agentsDoc, backtickMakeRE}, {"lefthook.yml", runMakeRE}}
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading .github/workflows: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yml") {
			files = append(files, citingFile{".github/workflows/" + e.Name(), runMakeRE})
		}
	}
	return files, nil
}
```

`internal/doctor/doctor.go` — replace `Checks` with:

```go
// Checks returns the checks gonext doctor runs, in output order.
func Checks() []Check {
	return []Check{
		{
			Name: "agent files",
			Fix:  "restore AGENTS.md, or re-add the pointer with gonext add agent <tool> --force",
			Run:  checkAgentFiles,
		},
		{
			Name: "make targets",
			Fix:  "add the target to the Makefile or update the file that cites it",
			Run:  checkMakeTargets,
		},
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `make test`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/scaffold/agents.go internal/scaffold/agents_pointer_test.go internal/doctor/files.go internal/doctor/files_test.go internal/doctor/doctor.go internal/doctor/doctor_test.go
git commit -m "feat: doctor checks agent files and cited make targets"
```

</details>

### Task 3: Git hooks and toolchain versions checks

<details>
<summary>Task 3: Git hooks and toolchain versions checks</summary>

**Files:**
- Create: `internal/doctor/env.go`
- Create: `internal/doctor/env_test.go`
- Modify: `internal/doctor/doctor.go` (`Checks`)
- Modify: `internal/doctor/doctor_test.go` (`TestChecks_Order`)

**Interfaces:**
- Consumes: `doctor.Check` (Task 1); `writeFile(t, root, rel, content)` and `assertErr(t, err, want)` from `internal/doctor/files_test.go` (Task 2).
- Produces:
  - `var runFunc func(ctx context.Context, dir, name string, args ...string) ([]byte, error)` — runs a command in `dir` and returns its stdout; tests substitute it.
  - `func checkGitHooks(ctx context.Context, root string) error`
  - `func checkToolchain(ctx context.Context, root string) error`
  - `func readToolPins(path string) (map[string]string, error)`
  - `func versionMatches(pin, found string) bool`
  - Test helper `func fakeRun(t *testing.T, outputs map[string]fakeOutput)` with `type fakeOutput struct { out string; err error }`, keyed by command name (`"git"`, `"go"`, `"pnpm"`); a name absent from the map returns `exec.ErrNotFound`.

- [ ] **Step 1: Write the failing tests**

`internal/doctor/env_test.go`:

```go
package doctor

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"testing"
)

type fakeOutput struct {
	out string
	err error
}

func fakeRun(t *testing.T, outputs map[string]fakeOutput) {
	t.Helper()
	orig := runFunc
	t.Cleanup(func() { runFunc = orig })
	runFunc = func(_ context.Context, _ string, name string, _ ...string) ([]byte, error) {
		o, ok := outputs[name]
		if !ok {
			return nil, exec.ErrNotFound
		}
		return []byte(o.out), o.err
	}
}

func TestCheckGitHooks(t *testing.T) {
	absHooks := filepath.Join(t.TempDir(), "hooks")
	tests := []struct {
		name    string
		gitOut  fakeOutput
		files   map[string]string
		absHook string
		wantErr string
	}{
		{
			name:   "relative hooks path with lefthook hook",
			gitOut: fakeOutput{out: ".git/hooks\n"},
			files:  map[string]string{".git/hooks/pre-commit": "#!/bin/sh\nlefthook run pre-commit\n"},
		},
		{
			name:    "absolute hooks path with lefthook hook",
			gitOut:  fakeOutput{out: absHooks + "\n"},
			absHook: "#!/bin/sh\nlefthook run pre-commit\n",
		},
		{
			name:    "no pre-commit hook",
			gitOut:  fakeOutput{out: ".git/hooks\n"},
			wantErr: "no pre-commit hook",
		},
		{
			name:    "pre-commit hook from another tool",
			gitOut:  fakeOutput{out: ".git/hooks\n"},
			files:   map[string]string{".git/hooks/pre-commit": "#!/bin/sh\nhusky\n"},
			wantErr: "pre-commit hook is not lefthook's",
		},
		{
			name:    "git fails",
			gitOut:  fakeOutput{err: errors.New("exit status 128")},
			wantErr: "git not found or not a git repository",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, content := range tt.files {
				writeFile(t, root, rel, content)
			}
			if tt.absHook != "" {
				writeFile(t, absHooks, "pre-commit", tt.absHook)
			}
			fakeRun(t, map[string]fakeOutput{"git": tt.gitOut})

			assertErr(t, checkGitHooks(context.Background(), root), tt.wantErr)
		})
	}
}

func TestReadToolPins(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "mise.toml", "# comment\n[tools]\ngo = \"1.26.7\"\n# pnpm = \"9\"\npnpm = \"11.24.0\" # pinned\n\"npm:@usebruno/cli\" = \"4.0.0\"\n\n[env]\ngo = \"not-a-pin\"\n")

	pins, err := readToolPins(filepath.Join(root, "mise.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"go": "1.26.7", "pnpm": "11.24.0", "npm:@usebruno/cli": "4.0.0"} {
		if pins[key] != want {
			t.Errorf("pins[%q] = %q, want %q", key, pins[key], want)
		}
	}
}

func TestVersionMatches(t *testing.T) {
	tests := []struct {
		pin, found string
		want       bool
	}{
		{"1.26.7", "1.26.7", true},
		{"1.26", "1.26.7", true},
		{"1.26", "1.260.1", false},
		{"1.26.7", "1.25.3", false},
	}
	for _, tt := range tests {
		if got := versionMatches(tt.pin, tt.found); got != tt.want {
			t.Errorf("versionMatches(%q, %q) = %v, want %v", tt.pin, tt.found, got, tt.want)
		}
	}
}

func TestCheckToolchain(t *testing.T) {
	tests := []struct {
		name     string
		miseToml string
		outputs  map[string]fakeOutput
		wantErr  string
	}{
		{
			name:     "exact match",
			miseToml: "[tools]\ngo = \"1.26.7\"\npnpm = \"11.24.0\"\n",
			outputs:  map[string]fakeOutput{"go": {out: "go1.26.7\n"}, "pnpm": {out: "11.24.0\n"}},
		},
		{
			name:     "prefix pin and latest",
			miseToml: "[tools]\ngo = \"1.26\"\npnpm = \"latest\"\n",
			outputs:  map[string]fakeOutput{"go": {out: "go1.26.7\n"}},
		},
		{
			name:     "mismatch",
			miseToml: "[tools]\ngo = \"1.26.7\"\n",
			outputs:  map[string]fakeOutput{"go": {out: "go1.25.3\n"}},
			wantErr:  "go: pinned 1.26.7, found 1.25.3",
		},
		{
			name:     "tool missing from PATH",
			miseToml: "[tools]\npnpm = \"11.24.0\"\n",
			outputs:  map[string]fakeOutput{},
			wantErr:  "pnpm: not runnable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "mise.toml", tt.miseToml)
			fakeRun(t, tt.outputs)

			assertErr(t, checkToolchain(context.Background(), root), tt.wantErr)
		})
	}
}

func TestCheckToolchain_MissingMiseToml(t *testing.T) {
	fakeRun(t, map[string]fakeOutput{})
	assertErr(t, checkToolchain(context.Background(), t.TempDir()), "reading mise.toml")
}
```

In `internal/doctor/doctor_test.go`, replace `TestChecks_Order` with:

```go
func TestChecks_Order(t *testing.T) {
	want := []string{"agent files", "make targets", "git hooks", "toolchain versions"}
	if got := checkNames(); !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `make test`
Expected: FAIL — `undefined: runFunc`, `undefined: checkGitHooks`, `undefined: checkToolchain`, `undefined: readToolPins`, `undefined: versionMatches`.

- [ ] **Step 3: Write minimal implementation**

`internal/doctor/env.go`:

```go
package doctor

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// runFunc runs name in dir and returns its stdout; overridden in tests.
var runFunc = func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	return cmd.Output()
}

type toolProbe struct {
	name   string
	argv   []string
	prefix string
}

var toolProbes = []toolProbe{
	{name: "go", argv: []string{"go", "env", "GOVERSION"}, prefix: "go"},
	{name: "pnpm", argv: []string{"pnpm", "--version"}},
}

func checkGitHooks(ctx context.Context, root string) error {
	out, err := runFunc(ctx, root, "git", "rev-parse", "--git-path", "hooks")
	if err != nil {
		return fmt.Errorf("git not found or not a git repository: %w", err)
	}
	hooks := strings.TrimSpace(string(out))
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(root, hooks)
	}
	data, err := os.ReadFile(filepath.Join(hooks, "pre-commit"))
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("no pre-commit hook")
	}
	if err != nil {
		return fmt.Errorf("reading pre-commit hook: %w", err)
	}
	if !bytes.Contains(data, []byte("lefthook")) {
		return errors.New("pre-commit hook is not lefthook's")
	}
	return nil
}

func checkToolchain(ctx context.Context, root string) error {
	pins, err := readToolPins(filepath.Join(root, "mise.toml"))
	if err != nil {
		return err
	}
	var problems []string
	for _, p := range toolProbes {
		pin := pins[p.name]
		if pin == "" || pin == "latest" {
			continue
		}
		out, err := runFunc(ctx, root, p.argv[0], p.argv[1:]...)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: not runnable (%v)", p.name, err))
			continue
		}
		found := strings.TrimPrefix(strings.TrimSpace(string(out)), p.prefix)
		if !versionMatches(pin, found) {
			problems = append(problems, fmt.Sprintf("%s: pinned %s, found %s", p.name, pin, found))
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func versionMatches(pin, found string) bool {
	return found == pin || strings.HasPrefix(found, pin+".")
}

// readToolPins reads only the [tools] table of mise.toml, line by line:
// gonext has no TOML dependency and needs nothing else from the file.
func readToolPins(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("reading mise.toml: %w", err)
	}
	defer f.Close()

	pins := map[string]string{}
	inTools := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			inTools = line == "[tools]"
			continue
		}
		if !inTools {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value, _, _ = strings.Cut(value, "#")
		pins[strings.Trim(strings.TrimSpace(key), `"`)] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("reading mise.toml: %w", err)
	}
	return pins, nil
}
```

`internal/doctor/doctor.go` — replace `Checks` with:

```go
// Checks returns the checks gonext doctor runs, in output order.
func Checks() []Check {
	return []Check{
		{
			Name: "agent files",
			Fix:  "restore AGENTS.md, or re-add the pointer with gonext add agent <tool> --force",
			Run:  checkAgentFiles,
		},
		{
			Name: "make targets",
			Fix:  "add the target to the Makefile or update the file that cites it",
			Run:  checkMakeTargets,
		},
		{
			Name: "git hooks",
			Fix:  "make hooks-install",
			Run:  checkGitHooks,
		},
		{
			Name: "toolchain versions",
			Fix:  "run through make doctor (mise exec -- gonext doctor), or mise install",
			Run:  checkToolchain,
		},
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `make test`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/doctor/env.go internal/doctor/env_test.go internal/doctor/doctor.go internal/doctor/doctor_test.go
git commit -m "feat: doctor checks git hooks and toolchain versions"
```

</details>

### Task 4: Database check

<details>
<summary>Task 4: Database check</summary>

**Files:**
- Modify: `internal/doctor/env.go` (add `dbPingTimeout`, `checkDatabase`, pgx and `time` imports)
- Modify: `internal/doctor/env_test.go` (add database tests)
- Modify: `internal/doctor/doctor.go` (`Checks`)
- Modify: `internal/doctor/doctor_test.go` (`TestChecks_Order`)

**Interfaces:**
- Consumes: `doctor.Check` (Task 1); `assertErr(t, err, want)` (Task 2).
- Produces: `const dbPingTimeout = 3 * time.Second`, `func checkDatabase(ctx context.Context, root string) error`.

- [ ] **Step 1: Write the failing tests**

Append to `internal/doctor/env_test.go`, adding `"net"` and `"time"` to its imports:

```go
func TestCheckDatabase_Unset(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	assertErr(t, checkDatabase(context.Background(), t.TempDir()), "DATABASE_URL is not set")
}

func TestCheckDatabase_Unreachable(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("DATABASE_URL", "postgres://u:p@"+addr+"/db?sslmode=disable")

	start := time.Now()
	err = checkDatabase(context.Background(), t.TempDir())

	assertErr(t, err, "DATABASE_URL")
	if elapsed := time.Since(start); elapsed > dbPingTimeout+time.Second {
		t.Errorf("checkDatabase took %v, want at most about %v", elapsed, dbPingTimeout)
	}
}
```

In `internal/doctor/doctor_test.go`, replace `TestChecks_Order` with:

```go
func TestChecks_Order(t *testing.T) {
	want := []string{"agent files", "make targets", "git hooks", "database", "toolchain versions"}
	if got := checkNames(); !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `make test`
Expected: FAIL — `undefined: checkDatabase`, `undefined: dbPingTimeout`.

- [ ] **Step 3: Write minimal implementation**

`internal/doctor/env.go` — add `"time"` and `"github.com/jackc/pgx/v5"` to the imports, then add:

```go
const dbPingTimeout = 3 * time.Second

func checkDatabase(ctx context.Context, _ string) error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(ctx, dbPingTimeout)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	var parseErr *pgconn.ParseConfigError
	if errors.As(err, &parseErr) {
		// pgx redacts the password only on a best-effort basis; never echo the string.
		return errors.New("DATABASE_URL is not a valid connection string")
	}
	if err != nil {
		return fmt.Errorf("connecting to DATABASE_URL: %w", err)
	}
	defer conn.Close(context.Background())
	if err := conn.Ping(ctx); err != nil {
		return fmt.Errorf("pinging DATABASE_URL: %w", err)
	}
	return nil
}
```

`internal/doctor/doctor.go` — in `Checks`, insert this entry between the `git hooks` and `toolchain versions` entries:

```go
		{
			Name: "database",
			Fix:  "run through make doctor (mise exec -- gonext doctor); if it still fails, make db-up",
			Run:  checkDatabase,
		},
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `make test`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/doctor/env.go internal/doctor/env_test.go internal/doctor/doctor.go internal/doctor/doctor_test.go
git commit -m "feat: doctor checks the database is reachable"
```

</details>

### Task 5: Generated code check

<details>
<summary>Task 5: Generated code check</summary>

**Files:**
- Create: `internal/doctor/generated.go`
- Create: `internal/doctor/generated_test.go`
- Modify: `internal/doctor/doctor.go` (`Checks`)
- Modify: `internal/doctor/doctor_test.go` (`TestChecks_Order`)

**Interfaces:**
- Consumes: `generate.RunAll(ctx context.Context, root string, check bool) error`, `openapi.Check(ctx context.Context, root string) error`, `doctor.Check` (Task 1), `assertErr(t, err, want)` (Task 2).
- Produces: `var generateCheck, openapiCheck func(ctx context.Context, root string) error`, `func checkGenerated(ctx context.Context, root string) error`.

- [ ] **Step 1: Write the failing tests**

`internal/doctor/generated_test.go`:

```go
package doctor

import (
	"context"
	"errors"
	"testing"
)

func fakeGenerated(t *testing.T, genErr, apiErr error) *int {
	t.Helper()
	origGen, origAPI := generateCheck, openapiCheck
	t.Cleanup(func() { generateCheck, openapiCheck = origGen, origAPI })
	calls := 0
	generateCheck = func(context.Context, string) error { calls++; return genErr }
	openapiCheck = func(context.Context, string) error { calls++; return apiErr }
	return &calls
}

func TestCheckGenerated(t *testing.T) {
	wireStale := errors.New("wire_gen.go is stale (run gonext generate)")
	apiStale := errors.New("docs/openapi.yaml is stale; run `gonext openapi`")

	t.Run("both fresh", func(t *testing.T) {
		calls := fakeGenerated(t, nil, nil)
		assertErr(t, checkGenerated(context.Background(), t.TempDir()), "")
		if *calls != 2 {
			t.Errorf("calls = %d, want 2", *calls)
		}
	})

	t.Run("both stale are joined", func(t *testing.T) {
		calls := fakeGenerated(t, wireStale, apiStale)
		err := checkGenerated(context.Background(), t.TempDir())
		if !errors.Is(err, wireStale) || !errors.Is(err, apiStale) {
			t.Fatalf("err = %v, want both stale errors", err)
		}
		if *calls != 2 {
			t.Errorf("calls = %d, want 2 (openapi checked even after wire failed)", *calls)
		}
	})
}
```

In `internal/doctor/doctor_test.go`, replace `TestChecks_Order` with:

```go
func TestChecks_Order(t *testing.T) {
	want := []string{"agent files", "make targets", "git hooks", "generated code", "database", "toolchain versions"}
	if got := checkNames(); !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `make test`
Expected: FAIL — `undefined: generateCheck`, `undefined: openapiCheck`, `undefined: checkGenerated`.

- [ ] **Step 3: Write minimal implementation**

`internal/doctor/generated.go`:

```go
package doctor

import (
	"context"
	"errors"

	"github.com/dennys-bd/gonext/internal/generate"
	"github.com/dennys-bd/gonext/internal/openapi"
)

// generateCheck and openapiCheck are overridden in tests to avoid
// running wire and `go run` for real.
var (
	generateCheck = func(ctx context.Context, root string) error { return generate.RunAll(ctx, root, true) }
	openapiCheck  = openapi.Check
)

func checkGenerated(ctx context.Context, root string) error {
	return errors.Join(generateCheck(ctx, root), openapiCheck(ctx, root))
}
```

`internal/doctor/doctor.go` — in `Checks`, insert this entry between the `git hooks` and `database` entries:

```go
		{
			Name: "generated code",
			Fix:  "gonext generate, then make openapi",
			Run:  checkGenerated,
		},
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `make test`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/doctor/generated.go internal/doctor/generated_test.go internal/doctor/doctor.go internal/doctor/doctor_test.go
git commit -m "feat: doctor checks generated code is fresh"
```

</details>

### Task 6: Bruno coverage check

<details>
<summary>Task 6: Bruno coverage check</summary>

**Files:**
- Create: `internal/doctor/bruno.go`
- Create: `internal/doctor/bruno_test.go`
- Modify: `internal/doctor/doctor.go` (`Checks`)
- Modify: `internal/doctor/doctor_test.go` (`TestChecks_Order`)

**Interfaces:**
- Consumes: `openapi.Load(root string) (*openapi.Document, error)` (returns an error containing `docs/openapi.yaml not found` when the file is absent), `(*openapi.Document).Operations() []openapi.Operation` (fields `OperationID`, `Method` upper-case such as `"GET"`, `Path`), `doctor.Check` (Task 1), `writeFile` and `assertErr` (Task 2).
- Produces: `type bruRequest struct { method string; segments []string }`, `func checkBruno(ctx context.Context, root string) error`, `func parseBru(data []byte) (bruRequest, bool)`, `func segmentsMatch(template, got []string) bool`.

- [ ] **Step 1: Write the failing tests**

`internal/doctor/bruno_test.go`:

```go
package doctor

import (
	"context"
	"slices"
	"testing"
)

const brunoDoc = `paths:
  /stubs:
    post:
      operationId: create-stub
  /stubs/{id}:
    get:
      operationId: get-stub
`

func bru(method, url string) string {
	return "meta {\n  name: X\n  type: http\n}\n\n" + method + " {\n  url: " + url + "\n  body: none\n}\n"
}

func TestParseBru(t *testing.T) {
	req, ok := parseBru([]byte(bru("get", "{{baseUrl}}/stubs/{{stubId}}?verbose=1")))
	if !ok {
		t.Fatal("parseBru: ok = false, want true")
	}
	if req.method != "GET" || !slices.Equal(req.segments, []string{"stubs", "{{stubId}}"}) {
		t.Errorf("parseBru = %+v, want GET [stubs {{stubId}}]", req)
	}
	if _, ok := parseBru([]byte("vars {\n  baseUrl: http://localhost\n}\n")); ok {
		t.Error("parseBru on a non-request file: ok = true, want false")
	}
}

func TestSegmentsMatch(t *testing.T) {
	tests := []struct {
		template, got []string
		want          bool
	}{
		{[]string{"stubs", "{id}"}, []string{"stubs", "{{stubId}}"}, true},
		{[]string{"stubs", "{id}"}, []string{"stubs", "does-not-exist"}, true},
		{[]string{"stubs", "{id}"}, []string{"stubs"}, false},
		{[]string{"stubs", "{id}"}, []string{"stubs", ""}, false},
		{[]string{"users", "me"}, []string{"users", "login"}, false},
	}
	for _, tt := range tests {
		if got := segmentsMatch(tt.template, tt.got); got != tt.want {
			t.Errorf("segmentsMatch(%v, %v) = %v, want %v", tt.template, tt.got, got, tt.want)
		}
	}
}

func TestCheckBruno(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		wantErr string
	}{
		{
			name: "every operation covered",
			files: map[string]string{
				"docs/bruno/example/Create Stub.bru": bru("post", "{{baseUrl}}/stubs"),
				"docs/bruno/example/Get Stub.bru":    bru("get", "{{baseUrl}}/stubs/{{stubId}}"),
			},
		},
		{
			name: "method mismatch is not coverage",
			files: map[string]string{
				"docs/bruno/example/Create Stub.bru": bru("post", "{{baseUrl}}/stubs"),
				"docs/bruno/example/Get Stub.bru":    bru("delete", "{{baseUrl}}/stubs/{{stubId}}"),
			},
			wantErr: "GET /stubs/{id} (get-stub)",
		},
		{
			name: "environments folder is skipped",
			files: map[string]string{
				"docs/bruno/example/Create Stub.bru": bru("post", "{{baseUrl}}/stubs"),
				"docs/bruno/environments/Local.bru":  bru("get", "{{baseUrl}}/stubs/1"),
			},
			wantErr: "GET /stubs/{id} (get-stub)",
		},
		{
			name:    "no collection at all",
			files:   map[string]string{},
			wantErr: "POST /stubs (create-stub)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeFile(t, root, "docs/openapi.yaml", brunoDoc)
			for rel, content := range tt.files {
				writeFile(t, root, rel, content)
			}
			assertErr(t, checkBruno(context.Background(), root), tt.wantErr)
		})
	}
}

func TestCheckBruno_MissingDocument(t *testing.T) {
	assertErr(t, checkBruno(context.Background(), t.TempDir()), "docs/openapi.yaml not found")
}
```

In `internal/doctor/doctor_test.go`, replace `TestChecks_Order` with:

```go
func TestChecks_Order(t *testing.T) {
	want := []string{"agent files", "make targets", "git hooks", "generated code", "database", "toolchain versions", "bruno coverage"}
	if got := checkNames(); !slices.Equal(got, want) {
		t.Errorf("Checks() names = %v, want %v", got, want)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `make test`
Expected: FAIL — `undefined: parseBru`, `undefined: segmentsMatch`, `undefined: checkBruno`.

- [ ] **Step 3: Write minimal implementation**

`internal/doctor/bruno.go`:

```go
package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dennys-bd/gonext/internal/openapi"
)

var (
	bruMethodRE = regexp.MustCompile(`(?m)^(get|post|put|patch|delete|head|options)\s*\{`)
	bruURLRE    = regexp.MustCompile(`(?m)^\s*url:\s*(\S+)`)
)

type bruRequest struct {
	method   string
	segments []string
}

func checkBruno(_ context.Context, root string) error {
	doc, err := openapi.Load(root)
	if err != nil {
		return err
	}
	reqs, err := bruRequests(filepath.Join(root, "docs", "bruno"))
	if err != nil {
		return err
	}
	var uncovered []string
	for _, op := range doc.Operations() {
		if !covered(op, reqs) {
			uncovered = append(uncovered, fmt.Sprintf("%s %s (%s)", op.Method, op.Path, op.OperationID))
		}
	}
	if len(uncovered) > 0 {
		return fmt.Errorf("operations with no .bru request: %s", strings.Join(uncovered, "; "))
	}
	return nil
}

func bruRequests(dir string) ([]bruRequest, error) {
	var reqs []bruRequest
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "environments" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(p) != ".bru" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if req, ok := parseBru(data); ok {
			reqs = append(reqs, req)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading docs/bruno: %w", err)
	}
	return reqs, nil
}

func parseBru(data []byte) (bruRequest, bool) {
	m := bruMethodRE.FindSubmatch(data)
	u := bruURLRE.FindSubmatch(data)
	if m == nil || u == nil {
		return bruRequest{}, false
	}
	path := strings.TrimPrefix(string(u[1]), "{{baseUrl}}")
	path, _, _ = strings.Cut(path, "?")
	return bruRequest{method: strings.ToUpper(string(m[1])), segments: splitPath(path)}, true
}

func covered(op openapi.Operation, reqs []bruRequest) bool {
	template := splitPath(op.Path)
	for _, r := range reqs {
		if r.method == op.Method && segmentsMatch(template, r.segments) {
			return true
		}
	}
	return false
}

func segmentsMatch(template, got []string) bool {
	if len(template) != len(got) {
		return false
	}
	for i, seg := range template {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			if got[i] == "" {
				return false
			}
			continue
		}
		if seg != got[i] {
			return false
		}
	}
	return true
}

func splitPath(p string) []string {
	return strings.Split(strings.Trim(p, "/"), "/")
}
```

`internal/doctor/doctor.go` — in `Checks`, append this entry after the `toolchain versions` entry:

```go
		{
			Name: "bruno coverage",
			Fix:  "add a .bru request under docs/bruno/ (see AGENTS.md, Bruno collection)",
			Run:  checkBruno,
		},
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `make test`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/doctor/bruno.go internal/doctor/bruno_test.go internal/doctor/doctor.go internal/doctor/doctor_test.go
git commit -m "feat: doctor checks every operation has a Bruno request"
```

</details>

### Task 7: make doctor in the scaffolded project

<details>
<summary>Task 7: make doctor in the scaffolded project</summary>

**Files:**
- Modify: `templates/Makefile:5` (`.PHONY`) and the end of the file (after `hooks-install`)
- Modify: `templates/AGENTS.md` (end of the "Toolchains (mise)" section)
- Modify: `golden/Makefile`, `golden/AGENTS.md` (identical edits)
- Test: `cmd/scaffold/copy_golden_test.go` (`TestCopy_GoldenSnapshot`, existing)

**Interfaces:**
- Consumes: the `gonext doctor` subcommand (Tasks 1–6).
- Produces: a `doctor` Makefile target in every generated project; `make doctor` is now cited by `AGENTS.md`, which the make targets check (Task 2) verifies.

- [ ] **Step 1: Write the failing test**

Edit only `templates/` first. In `templates/Makefile`, append ` doctor` to the end of the `.PHONY:` line (line 5, after `hooks-install`), and add at the end of the file:

```make

doctor: ## Check that this project's setup still matches its guardrails
	mise exec -- gonext doctor
```

In `templates/AGENTS.md`, after the "Toolchains (mise)" paragraph that ends with ``it only expects `go` and `pnpm` on `PATH`.``, add a blank line and this paragraph:

```markdown
`make doctor` checks that this project's setup still matches these guardrails: agent files, the make targets they cite, the git hooks, generated code, the database, toolchain versions and Bruno coverage. Each failure prints a fix; run it when something in the setup looks off.
```

- [ ] **Step 2: Run test to verify it fails**

Run: `make test`
Expected: FAIL — `TestCopy_GoldenSnapshot` reports `Makefile` and `AGENTS.md` differ between the copied templates and `golden/`.

- [ ] **Step 3: Write minimal implementation**

Apply the same two edits byte-for-byte to `golden/Makefile` (the `.PHONY` line and the `doctor` target at the end) and `golden/AGENTS.md` (the same paragraph after the same sentence). Neither spot contains the `[PROJECT-NAME]` token, so the text is identical. (`make golden` gives the same result but needs network access for `pnpm install`.) Then confirm nothing else changed under `golden/`:

```bash
git status --short golden/
```

Expected: only ` M golden/AGENTS.md` and ` M golden/Makefile`.

- [ ] **Step 4: Run test to verify it passes**

Run: `make test`
Expected: PASS

Manual check (needs Docker and a `gonext` built from this branch): run `make install` at the repo root, then in `golden/`: `make db-up`, `make hooks-install`, `make doctor` → seven `ok` lines, exit 0. Then `cd golden && env -u DATABASE_URL "$(go env GOPATH)/bin/gonext" doctor` → `FAIL database: DATABASE_URL is not set` plus its fix line, exit 1. Note: `golden/` has no `.git` of its own, so `make hooks-install` and the git hooks check act on the enclosing gonext repository's hooks directory.

- [ ] **Step 5: Commit**

```bash
git add templates/Makefile templates/AGENTS.md golden/Makefile golden/AGENTS.md
git commit -m "feat: make doctor target in generated projects"
```

</details>

## Self-review notes

- Spec coverage: command line and usage (Task 1); `Check`/`Result`/`Checks`/`RunAll` types (Task 1); `AgentPointerFiles` (Task 2); spec checks 1–2 (Task 2), 3 and 6 (Task 3), 5 (Task 4), 4 (Task 5), 7 (Task 6); `templates/Makefile` target, `templates/AGENTS.md` line and golden sync (Task 7). Once every task has landed, `Checks` follows the spec's order 1–7: agent files, make targets, git hooks, generated code, database, toolchain versions, bruno coverage.
- Every line of the spec's Tests section maps to a test above. The Done items that need Docker or a scratch copy of golden are manual checks, listed in Task 7.
- Placeholder scan: no TBD/TODO; every code step shows full code; each `Checks` change is shown in full or as an exact insertion with its position.
- Type consistency: the `runFunc` signature `(ctx, dir, name string, args ...string) ([]byte, error)` matches between `env.go` and `fakeRun`. `writeFile` and `assertErr` are defined once in `files_test.go` (Task 2) and reused. `openapi.Operation.Method` is upper-case (`Operations()` sets `"GET"`…), matching `parseBru`'s `ToUpper`.
- Ordering: `make test` stays green after every task, because `Checks` grows by one or two entries per task and `TestChecks_Order` changes in the same task.
- Updated after the build: `printReport` indents multi-line errors (code review, LOW) and `checkDatabase` hides malformed `DATABASE_URL` values behind a fixed message (security review, LOW). Both are reflected in Task 1's and Task 4's code above, with `"strings"` and `"github.com/jackc/pgx/v5/pgconn"` added to the respective imports; their tests are `TestPrintReport_IndentsMultiLineErrors` and `TestCheckDatabase_MalformedURLHidesSecret`.
- Assumed: `doctor` defines its own `agentsDoc` constant instead of exporting `scaffold.agentsDoc` (the spec allowed either).
- Review (hive:plan-reviewer, round 1): approved, no Issues. Applied the advisory note on Task 7's manual check (portable binary path; golden shares the enclosing repo's hooks). Kept `Makefile has no target …` capitalised because it starts with a file name.
- Assumed: golden is synced by mirroring the two edits instead of running `make golden`, which needs network access. The drift test proves they match.
