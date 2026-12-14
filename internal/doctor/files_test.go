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
