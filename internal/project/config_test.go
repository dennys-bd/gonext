package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		content *string
		want    string
		wantErr string
	}{
		{name: "postgres", content: ptr("database: postgres\n"), want: "postgres"},
		{name: "sqlite with unknown keys", content: ptr("database: sqlite\nfuture: x\n"), want: "sqlite"},
		{name: "missing file", content: nil, wantErr: "no gonext.yaml in %ROOT%: not a gonext project (run gonext from the project root)"},
		{name: "bad value", content: ptr("database: oracle\n"), wantErr: `gonext.yaml: database must be postgres, mysql or sqlite, got "oracle"`},
		{name: "empty value", content: ptr("{}\n"), wantErr: `gonext.yaml: database must be postgres, mysql or sqlite, got ""`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if tt.content != nil {
				if err := os.WriteFile(filepath.Join(root, ConfigFile), []byte(*tt.content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			cfg, err := Load(root)
			if tt.wantErr != "" {
				want := strings.ReplaceAll(tt.wantErr, "%ROOT%", root)
				if err == nil || err.Error() != want {
					t.Fatalf("Load: got error %v, want %q", err, want)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: unexpected error: %v", err)
			}
			if cfg.Database != tt.want {
				t.Errorf("Database = %q, want %q", cfg.Database, tt.want)
			}
		})
	}
}

func TestLoad_UnparseableKeepsPrefix(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ConfigFile), []byte("database: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Load(root)
	if err == nil || !strings.HasPrefix(err.Error(), "gonext.yaml: yaml: ") {
		t.Fatalf("Load: got %v, want a gonext.yaml: yaml: … error", err)
	}
}

func ptr(s string) *string { return &s }
