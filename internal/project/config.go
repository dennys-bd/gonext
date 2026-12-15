package project

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"gopkg.in/yaml.v3"
)

// ConfigFile is the settings file gonext init writes at a project's root.
const ConfigFile = "gonext.yaml"

// Databases are the databases a project can be scaffolded for, default first.
var Databases = []string{"postgres", "mysql", "sqlite"}

// AuthPolicies are the values --auth and resource.auth accept, default first.
var AuthPolicies = []string{"all", "mutations", "public"}

// SnakeCase matches the names gonext generates code from.
var SnakeCase = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// Config is a generated project's gonext.yaml.
type Config struct {
	Database string         `yaml:"database"`
	Resource ResourceConfig `yaml:"resource"`
	Doctor   DoctorConfig   `yaml:"doctor"`
}

// ResourceConfig holds the defaults gonext resource create uses for flags not given.
type ResourceConfig struct {
	Auth    string            `yaml:"auth"`
	Plurals map[string]string `yaml:"plurals"`
}

// DoctorConfig holds gonext doctor's preferences.
type DoctorConfig struct {
	Skip []string `yaml:"skip"`
}

// Load reads and validates root/gonext.yaml; a missing file means root is
// not a gonext project. An unknown key is an error.
func Load(root string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(root, ConfigFile))
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, notAProject(root)
	}
	if err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", ConfigFile, err)
	}
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	// io.EOF is a file with no content: validate reports the missing database.
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	if err := cfg.validate(); err != nil {
		return Config{}, fmt.Errorf("%s: %w", ConfigFile, err)
	}
	return cfg, nil
}

func (c Config) validate() error {
	if !slices.Contains(Databases, c.Database) {
		return fmt.Errorf("database must be postgres, mysql or sqlite, got %q", c.Database)
	}
	if c.Resource.Auth != "" && !slices.Contains(AuthPolicies, c.Resource.Auth) {
		return fmt.Errorf("resource.auth must be all, mutations or public, got %q", c.Resource.Auth)
	}
	for _, name := range slices.Sorted(maps.Keys(c.Resource.Plurals)) {
		plural := c.Resource.Plurals[name]
		if !SnakeCase.MatchString(name) || !SnakeCase.MatchString(plural) {
			return fmt.Errorf("resource.plurals: %q must be snake_case", name+": "+plural)
		}
	}
	return nil
}
