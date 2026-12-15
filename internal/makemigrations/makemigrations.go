package makemigrations

import (
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/dennys-bd/gonext/internal/generate"
)

// Options configures Run.
type Options struct {
	// Database is gonext.yaml's database; sqlite refuses what it cannot run.
	Database string
	Rename   Renamer
	Warn     func(string)
}

// Run writes domain's next migration from the difference between its Bun
// models and its migrations, and returns its root-relative path, or "" when
// there is no change. Nothing is written when any change fails.
func Run(root, domain string, opts Options) (string, error) {
	base := filepath.Join(root, "backend", domain)
	state, err := Replay(filepath.Join(base, "migrations"), opts.Warn)
	if err != nil {
		return "", err
	}
	models, err := ParseModels(filepath.Join(base, "internal", "infrastructure", "sqlrepo"))
	if err != nil {
		return "", err
	}
	cs, err := diff(state, models, opts.Rename, opts.Warn)
	if err != nil || len(cs) == 0 {
		return "", err
	}
	if opts.Database == "sqlite" {
		for _, c := range cs {
			if c.sqlite != "" {
				return "", errors.New(c.sqlite)
			}
		}
	}
	body, err := renderMigration(cs)
	if err != nil {
		return "", err
	}
	return generate.WriteMigration(root, domain, migrationName(cs), body)
}

// Domains lists, sorted, every backend/<domain> that has a migrations dir.
func Domains(root string) ([]string, error) {
	dirs, err := filepath.Glob(filepath.Join(root, "backend", "*", "migrations"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, d := range dirs {
		if info, err := os.Stat(d); err == nil && info.IsDir() {
			out = append(out, filepath.Base(filepath.Dir(d)))
		}
	}
	sort.Strings(out)
	return out, nil
}
