package project

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dennys-bd/gonext/core/config"
)

// ConfigFile is the settings file gonext init writes at a project's root.
const ConfigFile = "gonext.go"

// Databases are the databases a project can be scaffolded for, default first.
var Databases = []string{"postgres", "mysql", "sqlite"}

// AuthPolicies are the values --auth and Resource.Auth accept, default first.
var AuthPolicies = []string{"all", "mutations", "public"}

//go:embed runner_template.go.tmpl
var settingsRunner []byte

// runFunc runs the settings runner and returns its stdout; overridden in
// tests to avoid invoking `go run`.
var runFunc = runCapture

// Load compiles root/gonext.go on its own, runs it and validates the settings
// it sets; a missing file means root is not a gonext project. It needs go on PATH.
func Load(ctx context.Context, root string) (config.Config, error) {
	if _, err := Root(root); err != nil {
		return config.Config{}, err
	}
	cfg, err := readSettings(ctx, root)
	if err == nil {
		err = validate(cfg)
	}
	if err != nil {
		return config.Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	return cfg, nil
}

// readSettings keeps the runner out of the project: a .go file under backend/
// would trigger gonext dev's rebuild, and two commands would share it.
func readSettings(ctx context.Context, root string) (config.Config, error) {
	modulePath, err := ModulePath(root)
	if err != nil {
		return config.Config{}, err
	}
	dir, err := os.MkdirTemp("", "gonext-settings-")
	if err != nil {
		return config.Config{}, fmt.Errorf("creating the settings runner: %w", err)
	}
	defer os.RemoveAll(dir)
	runner := filepath.Join(dir, "main.go")
	source := bytes.ReplaceAll(settingsRunner, []byte(ModulePathToken), []byte(modulePath))
	if err := os.WriteFile(runner, source, runnerFileMode); err != nil {
		return config.Config{}, fmt.Errorf("writing the settings runner: %w", err)
	}

	out, err := runFunc(ctx, root, "go", "run", runner)
	if err != nil {
		return config.Config{}, err
	}
	var cfg config.Config
	if err := json.Unmarshal(out, &cfg); err != nil {
		return config.Config{}, errors.New("it must not print to standard output")
	}
	return cfg, nil
}

func validate(cfg config.Config) error {
	if !slices.Contains(Databases, cfg.Database) {
		return fmt.Errorf("Database must be postgres, mysql or sqlite, got %q", cfg.Database)
	}
	if cfg.Resource.Auth != "" && !slices.Contains(AuthPolicies, cfg.Resource.Auth) {
		return fmt.Errorf("Resource.Auth must be all, mutations or public, got %q", cfg.Resource.Auth)
	}
	return nil
}

func runCapture(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, runError(stderr.String(), err)
	}
	return out, nil
}

// runError prefers what go run wrote over its exit status.
func runError(stderr string, err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("go is not on PATH: run through make, or mise exec -- gonext <command>")
	}
	var lines []string
	for line := range strings.Lines(stderr) {
		if !strings.HasPrefix(line, "exit status ") {
			lines = append(lines, line)
		}
	}
	if text := strings.TrimSpace(strings.Join(lines, "")); text != "" {
		return errors.New(text)
	}
	return err
}
