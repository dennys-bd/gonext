package doctor

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func projectDir(t *testing.T, database string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gonext.yaml"), []byte("database: "+database+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCheckDatabase_MissingMarker(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost/db")
	assertErr(t, checkDatabase(context.Background(), t.TempDir()), "no gonext.yaml in")
}

func TestCheckDatabase_SQLite(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DATABASE_URL", "file:"+filepath.Join(dir, "app.db")+"?_pragma=foreign_keys(1)")
	if err := checkDatabase(context.Background(), projectDir(t, "sqlite")); err != nil {
		t.Errorf("writable directory: %v", err)
	}

	t.Setenv("DATABASE_URL", "file:"+filepath.Join(dir, "missing", "app.db"))
	assertErr(t, checkDatabase(context.Background(), projectDir(t, "sqlite")), "does not exist")

	t.Setenv("DATABASE_URL", "file::memory:")
	assertErr(t, checkDatabase(context.Background(), projectDir(t, "sqlite")), "DATABASE_URL names no SQLite file")
}

func TestCheckDatabase_MySQLUnreachable(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	t.Setenv("DATABASE_URL", "mysql://u:s3cret-pw@"+addr+"/db")

	err = checkDatabase(context.Background(), projectDir(t, "mysql"))

	assertErr(t, err, "DATABASE_URL")
	if strings.Contains(err.Error(), "s3cret-pw") {
		t.Errorf("error leaks the password: %v", err)
	}
}

func TestCheckDatabase_Unset(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	assertErr(t, checkDatabase(context.Background(), projectDir(t, "postgres")), "DATABASE_URL is not set")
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
	err = checkDatabase(context.Background(), projectDir(t, "postgres"))

	assertErr(t, err, "DATABASE_URL")
	if elapsed := time.Since(start); elapsed > dbPingTimeout+time.Second {
		t.Errorf("checkDatabase took %v, want at most about %v", elapsed, dbPingTimeout)
	}
}

func TestCheckDatabase_MalformedURLHidesSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app:s3cret-pw@localhost:notaport/db")

	err := checkDatabase(context.Background(), projectDir(t, "postgres"))

	assertErr(t, err, "DATABASE_URL is not a valid connection string")
	if strings.Contains(err.Error(), "s3cret-pw") {
		t.Errorf("error leaks the password: %v", err)
	}
}

func TestMySQLConfig_DecodesCredentials(t *testing.T) {
	cfg, err := mysqlConfig("mysql://app:p%40ss%25w@localhost:3306/app")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.User != "app" || cfg.Passwd != "p@ss%w" || cfg.Addr != "localhost:3306" || cfg.DBName != "app" {
		t.Errorf("mysqlConfig = %+v", cfg)
	}
}
