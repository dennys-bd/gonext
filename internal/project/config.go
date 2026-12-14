package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"
)

// ConfigFile is the settings file gonext init writes at a project's root.
const ConfigFile = "gonext.yaml"

// Databases are the databases a project can be scaffolded for, default first.
var Databases = []string{"postgres", "mysql", "sqlite"}

// Config is a generated project's gonext.yaml.
type Config struct {
	Database string `yaml:"database"`
}

// Load reads and validates root/gonext.yaml; a missing file means root is
// not a gonext project.
func Load(root string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(root, ConfigFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("no %s in %s: not a gonext project (run gonext from the project root)", ConfigFile, root)
	}
	if err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", ConfigFile, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	if !slices.Contains(Databases, cfg.Database) {
		return Config{}, fmt.Errorf("%s: database must be postgres, mysql or sqlite, got %q", ConfigFile, cfg.Database)
	}
	return cfg, nil
}
