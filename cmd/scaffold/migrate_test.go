package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMigrateArgs(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantTarget string
		wantYes    bool
		wantErr    bool
	}{
		{name: "no args applies everything", args: []string{}},
		{name: "target only", args: []string{"users/0002"}, wantTarget: "users/0002"},
		{name: "target and yes", args: []string{"users/0002", "--yes"}, wantTarget: "users/0002", wantYes: true},
		{name: "yes before target", args: []string{"--yes", "users/zero"}, wantTarget: "users/zero", wantYes: true},
		{name: "yes only, no target", args: []string{"--yes"}, wantYes: true},
		{name: "two positionals is a usage error", args: []string{"users/0002", "orders/0001"}, wantErr: true},
		{name: "unknown flag errors", args: []string{"--bogus"}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, yes, err := parseMigrateArgs(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("parseMigrateArgs(%v): expected error, got nil", tt.args)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseMigrateArgs(%v): unexpected error: %v", tt.args, err)
			}
			if target != tt.wantTarget {
				t.Errorf("target = %q, want %q", target, tt.wantTarget)
			}
			if yes != tt.wantYes {
				t.Errorf("yes = %v, want %v", yes, tt.wantYes)
			}
		})
	}
}

func TestRunMigrate_PlainGoModule(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "backend"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	var code int
	stderr := captureStderr(t, func() { code = runMigrate(nil) })

	if code != 1 || !strings.Contains(stderr, "not a gonext project") {
		t.Errorf("runMigrate = %d, stderr %q; want 1 and the not-a-project error", code, stderr)
	}
	if entries, err := os.ReadDir(filepath.Join(dir, "backend")); err != nil || len(entries) != 0 {
		t.Errorf("backend/ holds %v (err %v), want nothing written", entries, err)
	}
}

func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	old := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = old }()

	fn()

	w.Close()
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
