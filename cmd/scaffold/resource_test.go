package main

import (
	"reflect"
	"testing"

	"github.com/dennys-bd/gonext/internal/generate"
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
