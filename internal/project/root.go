// Package project locates a generated project's root and materializes the
// temporary runner files CLI-native subcommands `go run` inside it.
package project

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const goModFilename = "go.mod"

// Root checks that dir holds a gonext.yaml and returns it as an absolute path.
// It does not search parent directories, and it leaves the file's content to Load.
func Root(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolving absolute path: %w", err)
	}
	_, err = os.Stat(filepath.Join(abs, ConfigFile))
	if errors.Is(err, fs.ErrNotExist) {
		return "", notAProject(abs)
	}
	if err != nil {
		return "", fmt.Errorf("checking %s: %w", ConfigFile, err)
	}
	return abs, nil
}

func notAProject(dir string) error {
	return fmt.Errorf("no %s in %s: not a gonext project (run gonext from the project root)", ConfigFile, dir)
}

// ModulePath reads root's go.mod and returns its module path.
func ModulePath(root string) (string, error) {
	f, err := os.Open(filepath.Join(root, goModFilename))
	if err != nil {
		return "", fmt.Errorf("opening %s: %w", goModFilename, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if after, ok := strings.CutPrefix(line, "module "); ok {
			return strings.TrimSpace(after), nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("reading %s: %w", goModFilename, err)
	}
	return "", fmt.Errorf("no module declaration found in %s", goModFilename)
}
