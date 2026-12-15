package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/dennys-bd/gonext/core/config"
)

// stubRun replaces the settings runner and returns the path it was given.
func stubRun(t *testing.T, out string, err error) *string {
	t.Helper()
	orig := runFunc
	t.Cleanup(func() { runFunc = orig })
	var runner string
	runFunc = func(_ context.Context, _, _ string, args ...string) ([]byte, error) {
		runner = args[len(args)-1]
		if _, statErr := os.Stat(runner); statErr != nil {
			t.Errorf("the runner is not on disk while it runs: %v", statErr)
		}
		return []byte(out), err
	}
	return &runner
}

func TestLoad_Output(t *testing.T) {
	const databaseErr = "gonext.go: Database must be postgres, mysql or sqlite, got "
	tests := []struct {
		name, out string
		runErr    error
		want      config.Config
		wantErr   string
	}{
		{name: "every field", out: `{"database":"sqlite","resource":{"auth":"mutations"},"doctor":{"skip":["bruno coverage"]}}`, want: config.Config{
			Database: "sqlite", Resource: config.Resource{Auth: "mutations"}, Doctor: config.Doctor{Skip: []string{"bruno coverage"}},
		}},
		{name: "absent fields are empty", out: `{"database":"mysql"}`, want: config.Config{Database: "mysql"}},
		{name: "unknown field from a newer gonext", out: `{"database":"mysql","server":{"port":1}}`, want: config.Config{Database: "mysql"}},
		{name: "bad database", out: `{"database":"oracle"}`, wantErr: databaseErr + `"oracle"`},
		{name: "no database", out: `{}`, wantErr: databaseErr + `""`},
		{name: "bad auth", out: `{"database":"mysql","resource":{"auth":"owner"}}`, wantErr: `gonext.go: Resource.Auth must be all, mutations or public, got "owner"`},
		{name: "prints something else", out: "hello\n" + `{"database":"mysql"}`, wantErr: "gonext.go: it must not print to standard output"},
		{name: "failed run", runErr: errors.New("boom"), wantErr: "gonext.go: boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			writeConfig(t, root)
			writeGoMod(t, root, "example.com/foo")
			runner := stubRun(t, tt.out, tt.runErr)

			cfg, err := Load(context.Background(), root)

			if _, statErr := os.Stat(filepath.Dir(*runner)); !os.IsNotExist(statErr) {
				t.Errorf("the runner's directory was left behind: %v", statErr)
			}
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("Load: got error %v, want %q", err, tt.wantErr)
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

func TestLoad_MissingFile(t *testing.T) {
	root := t.TempDir()
	_, err := Load(context.Background(), root)
	want := "no gonext.go in " + root + ": not a gonext project (run gonext from the project root)"
	if err == nil || err.Error() != want {
		t.Errorf("Load: got error %v, want %q", err, want)
	}
}

func TestRunError(t *testing.T) {
	tests := []struct {
		name, stderr string
		err          error
		want         string
	}{
		{"go missing", "", &exec.Error{Name: "go", Err: exec.ErrNotFound}, "go is not on PATH: run through make, or mise exec -- gonext <command>"},
		{"compile error", "# app\n./gonext.go:5:2: unknown field Databse\n", errors.New("exit status 1"), "# app\n./gonext.go:5:2: unknown field Databse"},
		{"panic", "panic: boom\nexit status 2\n", errors.New("exit status 1"), "panic: boom"},
		{"nothing written", "", errors.New("signal: killed"), "signal: killed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := runError(tt.stderr, tt.err); got.Error() != tt.want {
				t.Errorf("runError = %q, want %q", got, tt.want)
			}
		})
	}
}

// settingsModule writes a module that resolves gonext to this checkout, with
// the given gonext.go and a package that does not compile.
func settingsModule(t *testing.T, content string) string {
	t.Helper()
	checkout, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	gonextMod, err := os.ReadFile(filepath.Join(checkout, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	// The go command refuses a module older than one it requires.
	goLine := regexp.MustCompile(`(?m)^go .+$`).FindString(string(gonextMod))
	root := t.TempDir()
	files := map[string]string{
		"go.mod":           fmt.Sprintf("module demo-app\n\n%s\n\nrequire github.com/dennys-bd/gonext v0.0.0\n\nreplace github.com/dennys-bd/gonext => %s\n", goLine, checkout),
		ConfigFile:         content,
		"broken/broken.go": "package broken\n\nfunc broken() { undefined() }\n",
	}
	for rel, data := range files {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func listFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		files = append(files, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestLoad_CompilesOnlyTheSettings(t *testing.T) {
	root := settingsModule(t, `package settings

import "github.com/dennys-bd/gonext/core/config"

const engine = "my" + "sql"

var Config = config.Config{Database: engine, Doctor: config.Doctor{Skip: []string{"database"}}}
`)
	before := listFiles(t, root)

	cfg, err := Load(context.Background(), root)

	if err != nil {
		t.Fatalf("Load: unexpected error: %v", err)
	}
	if want := (config.Config{Database: "mysql", Doctor: config.Doctor{Skip: []string{"database"}}}); !reflect.DeepEqual(cfg, want) {
		t.Errorf("Load = %+v, want %+v", cfg, want)
	}
	if after := listFiles(t, root); !reflect.DeepEqual(after, before) {
		t.Errorf("Load changed the project's files: %v, want %v", after, before)
	}
}

func TestLoad_NamesTheLineOfAMisspelledField(t *testing.T) {
	root := settingsModule(t, `package settings

import "github.com/dennys-bd/gonext/core/config"

var Config = config.Config{Databse: "mysql"}
`)

	_, err := Load(context.Background(), root)

	if err == nil || !strings.HasPrefix(err.Error(), "gonext.go: ") || !strings.Contains(err.Error(), "gonext.go:5:") || !strings.Contains(err.Error(), "unknown field Databse") {
		t.Errorf("Load: got error %v, want the compiler's, with the line", err)
	}
}
