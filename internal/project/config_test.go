package project

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	const databaseErr = `gonext.yaml: database must be postgres, mysql or sqlite, got ""`
	tests := []struct {
		name    string
		content *string
		want    Config
		wantErr string
	}{
		{name: "database only", content: ptr("database: postgres\n"), want: Config{Database: "postgres"}},
		{
			name:    "every key",
			content: ptr("database: sqlite\nresource:\n  auth: mutations\n  plurals:\n    pessoa: pessoas\ndoctor:\n  skip: [bruno coverage]\n"),
			want: Config{
				Database: "sqlite",
				Resource: ResourceConfig{Auth: "mutations", Plurals: map[string]string{"pessoa": "pessoas"}},
				Doctor:   DoctorConfig{Skip: []string{"bruno coverage"}},
			},
		},
		{name: "empty sections", content: ptr("database: mysql\nresource:\ndoctor:\n"), want: Config{Database: "mysql"}},
		{name: "missing file", content: nil, wantErr: "no gonext.yaml in %ROOT%: not a gonext project (run gonext from the project root)"},
		{name: "bad database", content: ptr("database: oracle\n"), wantErr: `gonext.yaml: database must be postgres, mysql or sqlite, got "oracle"`},
		{name: "no database", content: ptr("{}\n"), wantErr: databaseErr},
		{name: "empty file", content: ptr(""), wantErr: databaseErr},
		{name: "only comments", content: ptr("# nothing here\n"), wantErr: databaseErr},
		{name: "bad auth", content: ptr("database: postgres\nresource:\n  auth: owner\n"), wantErr: `gonext.yaml: resource.auth must be all, mutations or public, got "owner"`},
		{name: "bad plural key", content: ptr("database: postgres\nresource:\n  plurals:\n    Pessoa: pessoas\n"), wantErr: `gonext.yaml: resource.plurals: "Pessoa: pessoas" must be snake_case`},
		{name: "bad plural value", content: ptr("database: postgres\nresource:\n  plurals:\n    pessoa: Pessoas\n"), wantErr: `gonext.yaml: resource.plurals: "pessoa: Pessoas" must be snake_case`},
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
			if !reflect.DeepEqual(cfg, tt.want) {
				t.Errorf("Load = %+v, want %+v", cfg, tt.want)
			}
		})
	}
}

func TestLoad_RejectsUnknownKeys(t *testing.T) {
	tests := []struct{ name, content, want string }{
		{"top level", "database: sqlite\nresorce:\n", "line 2: field resorce not found"},
		{"inside a section", "database: sqlite\nresource:\n  atuh: all\n", "line 3: field atuh not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, ConfigFile), []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Load(root)
			if err == nil || !strings.HasPrefix(err.Error(), "gonext.yaml: ") || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load: got error %v, want a gonext.yaml error holding %q", err, tt.want)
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
