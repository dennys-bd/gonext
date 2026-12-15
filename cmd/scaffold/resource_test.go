package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/dennys-bd/gonext/internal/generate"
	"github.com/dennys-bd/gonext/internal/project"
)

func TestParseResourceCreateArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    resourceArgs
		wantErr string
	}{
		{
			name: "domain, name and fields",
			args: []string{"example", "product", "title:string", "price:int"},
			want: resourceArgs{spec: generate.ResourceSpec{Domain: "example", Name: "product", Fields: []string{"title:string", "price:int"}}},
		},
		{
			name: "--ops with a space",
			args: []string{"example", "product", "--ops", "create,get"},
			want: resourceArgs{spec: generate.ResourceSpec{Domain: "example", Name: "product"}, opsFlag: "create,get", opsSet: true},
		},
		{
			name: "--ops=value",
			args: []string{"example", "product", "--ops=create,get"},
			want: resourceArgs{spec: generate.ResourceSpec{Domain: "example", Name: "product"}, opsFlag: "create,get", opsSet: true},
		},
		{
			name: "--auth public",
			args: []string{"example", "product", "--auth", "public"},
			want: resourceArgs{spec: generate.ResourceSpec{Domain: "example", Name: "product", Auth: "public"}},
		},
		{
			name: "--plural categories",
			args: []string{"example", "category", "--plural", "categories"},
			want: resourceArgs{spec: generate.ResourceSpec{Domain: "example", Name: "category", Plural: "categories"}},
		},
		{
			name: "flags after positionals",
			args: []string{"example", "product", "title:string", "--ops", "create", "--auth", "public"},
			want: resourceArgs{spec: generate.ResourceSpec{Domain: "example", Name: "product", Fields: []string{"title:string"}, Auth: "public"}, opsFlag: "create", opsSet: true},
		},
		{
			name: "flag between positionals",
			args: []string{"example", "--ops", "create", "product"},
			want: resourceArgs{spec: generate.ResourceSpec{Domain: "example", Name: "product"}, opsFlag: "create", opsSet: true},
		},
		{
			name:    "unknown flag",
			args:    []string{"example", "product", "--bogus"},
			wantErr: `unknown flag "--bogus"`,
		},
		{
			name:    "--ops with no value",
			args:    []string{"example", "product", "--ops"},
			wantErr: "flag --ops needs a value",
		},
		{
			name:    "--auth with an empty value does not fall back to gonext.yaml",
			args:    []string{"example", "product", "--auth="},
			wantErr: "flag --auth needs a value",
		},
		{
			name:    "--plural with an empty value",
			args:    []string{"example", "product", "--plural", ""},
			wantErr: "flag --plural needs a value",
		},
		{
			name:    "single positional",
			args:    []string{"example"},
			wantErr: resourceCreateUsage,
		},
		{
			name:    "no positionals",
			args:    []string{"--ops", "create"},
			wantErr: resourceCreateUsage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseResourceCreateArgs(tt.args)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("parseResourceCreateArgs(%v): err = %v, want %q", tt.args, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseResourceCreateArgs(%v): unexpected error: %v", tt.args, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseResourceCreateArgs(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestResolveOps(t *testing.T) {
	promptCalled := false
	prompt := func(all []string) ([]string, error) {
		promptCalled = true
		return []string{"create"}, nil
	}

	t.Run("flag set", func(t *testing.T) {
		promptCalled = false
		got, err := resolveOps("create,get", true, false, prompt)
		if err != nil {
			t.Fatalf("resolveOps: unexpected error: %v", err)
		}
		if want := []string{"create", "get"}; !reflect.DeepEqual(got, want) {
			t.Errorf("resolveOps = %v, want %v", got, want)
		}
		if promptCalled {
			t.Error("resolveOps: prompt called although --ops was set")
		}
	})

	t.Run("no flag, not a TTY", func(t *testing.T) {
		promptCalled = false
		got, err := resolveOps("", false, false, prompt)
		if err != nil {
			t.Fatalf("resolveOps: unexpected error: %v", err)
		}
		if got != nil {
			t.Errorf("resolveOps = %v, want nil", got)
		}
		if promptCalled {
			t.Error("resolveOps: prompt called without a TTY")
		}
	})

	t.Run("no flag, TTY", func(t *testing.T) {
		promptCalled = false
		got, err := resolveOps("", false, true, prompt)
		if err != nil {
			t.Fatalf("resolveOps: unexpected error: %v", err)
		}
		if want := []string{"create"}; !reflect.DeepEqual(got, want) {
			t.Errorf("resolveOps = %v, want %v", got, want)
		}
		if !promptCalled {
			t.Error("resolveOps: prompt not called on a TTY")
		}
	})
}

func TestRunResource_UnknownVerb(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"generate"}} {
		if got := runResource(args); got != 1 {
			t.Errorf("runResource(%v) = %d, want 1", args, got)
		}
	}
}

func TestParseResourceEditArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    generate.ResourceEditSpec
		wantErr string
	}{
		{
			name: "flags in both spellings, repeated",
			args: []string{"example", "--add", "sku:string=unknown", "product", "--add=qty:int", "--rename", "title=name", "--unique", "sku"},
			want: generate.ResourceEditSpec{Domain: "example", Name: "product",
				Add:    []generate.FieldAdd{{Name: "sku", Type: "string", Initial: "unknown", HasInitial: true}, {Name: "qty", Type: "int"}},
				Rename: []generate.FieldRename{{Old: "title", New: "name"}},
				Unique: [][]string{{"sku"}}},
		},
		{name: "no operation", args: []string{"example", "product"}, wantErr: "resource edit needs at least one operation\n" + resourceEditUsage},
		{name: "missing name", args: []string{"example", "--index", "title"}, wantErr: resourceEditUsage},
		{name: "flag without value", args: []string{"example", "product", "--add"}, wantErr: "flag --add needs a value"},
		{name: "unknown flag", args: []string{"example", "product", "--ops", "create"}, wantErr: `unknown flag "--ops"`},
		{name: "malformed value", args: []string{"example", "product", "--rename", "title"}, wantErr: `invalid --rename "title": use old=new`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseResourceEditArgs(tt.args)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestResolveInitials(t *testing.T) {
	spec := generate.ResourceEditSpec{Add: []generate.FieldAdd{{Name: "sku", Type: "string", Initial: "x", HasInitial: true}, {Name: "qty", Type: "int"}}}
	var asked []string
	prompt := func(field, typ string) (string, error) {
		asked = append(asked, field+":"+typ)
		return "7", nil
	}
	got, err := resolveInitials(spec, true, prompt)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(asked, ",") != "qty:int" || got.Add[1].Initial != "7" || !got.Add[1].HasInitial || spec.Add[1].HasInitial {
		t.Errorf("asked %v, got %+v, input mutated: %v", asked, got.Add, spec.Add[1].HasInitial)
	}
	untouched, err := resolveInitials(spec, false, prompt)
	if err != nil || untouched.Add[1].HasInitial || len(asked) != 1 {
		t.Errorf("without a TTY the prompt ran or the spec changed: %+v, %v", untouched.Add, err)
	}
}

func TestRunResource_EditDispatch(t *testing.T) {
	if got := runResource([]string{"edit", "example", "product"}); got != 1 {
		t.Errorf("runResource(edit with no operation) = %d, want 1", got)
	}
}

func TestProjectRoot_RequiresGonextYAML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	_, _, err := projectRoot()
	if err == nil || !strings.HasPrefix(err.Error(), "no gonext.yaml in ") {
		t.Errorf("projectRoot: got %v, want the missing-marker error", err)
	}
}

func TestWithResourceDefaults(t *testing.T) {
	cfg := project.ResourceConfig{Auth: "mutations", Plurals: map[string]string{"pessoa": "pessoas"}}
	tests := []struct {
		name string
		spec generate.ResourceSpec
		cfg  project.ResourceConfig
		want generate.ResourceSpec
	}{
		{"file fills what no flag set", generate.ResourceSpec{Name: "pessoa"}, cfg, generate.ResourceSpec{Name: "pessoa", Auth: "mutations", Plural: "pessoas"}},
		{"flags win", generate.ResourceSpec{Name: "pessoa", Auth: "all", Plural: "povo"}, cfg, generate.ResourceSpec{Name: "pessoa", Auth: "all", Plural: "povo"}},
		{"name with no entry keeps the derived plural", generate.ResourceSpec{Name: "product"}, cfg, generate.ResourceSpec{Name: "product", Auth: "mutations"}},
		{"no settings", generate.ResourceSpec{Name: "product"}, project.ResourceConfig{}, generate.ResourceSpec{Name: "product"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withResourceDefaults(tt.spec, tt.cfg); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("withResourceDefaults = %+v, want %+v", got, tt.want)
			}
		})
	}
}
