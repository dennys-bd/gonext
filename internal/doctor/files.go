package doctor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dennys-bd/gonext/internal/scaffold"
)

const agentsDoc = "AGENTS.md"

var (
	backtickMakeRE = regexp.MustCompile("`make ([A-Za-z0-9_-]+)`")
	runMakeRE      = regexp.MustCompile(`(?m)^\s*(?:-\s*)?run:\s*make ([A-Za-z0-9_-]+)`)
	makeTargetRE   = regexp.MustCompile(`(?m)^([A-Za-z0-9_-]+):`)
)

type citingFile struct {
	path string
	re   *regexp.Regexp
}

func checkAgentFiles(_ context.Context, root string) error {
	if _, err := os.Stat(filepath.Join(root, agentsDoc)); err != nil {
		return fmt.Errorf("%s is missing", agentsDoc)
	}
	var orphans []string
	for _, rel := range scaffold.AgentPointerFiles() {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", rel, err)
		}
		if !bytes.Contains(data, []byte(agentsDoc)) {
			orphans = append(orphans, rel)
		}
	}
	if len(orphans) > 0 {
		return fmt.Errorf("%s do not mention %s", strings.Join(orphans, ", "), agentsDoc)
	}
	return nil
}

func checkMakeTargets(_ context.Context, root string) error {
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		return fmt.Errorf("reading Makefile: %w", err)
	}
	defined := map[string]bool{}
	for _, m := range makeTargetRE.FindAllSubmatch(makefile, -1) {
		defined[string(m[1])] = true
	}

	sources, err := citingFiles(root)
	if err != nil {
		return err
	}
	var missing []string
	seen := map[string]bool{}
	for _, src := range sources {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(src.path)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reading %s: %w", src.path, err)
		}
		for _, m := range src.re.FindAllSubmatch(data, -1) {
			entry := fmt.Sprintf("%s (cited by %s)", m[1], src.path)
			if defined[string(m[1])] || seen[entry] {
				continue
			}
			seen[entry] = true
			missing = append(missing, entry)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("Makefile has no target %s", strings.Join(missing, ", "))
	}
	return nil
}

func citingFiles(root string) ([]citingFile, error) {
	files := []citingFile{{agentsDoc, backtickMakeRE}, {"lefthook.yml", runMakeRE}}
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading .github/workflows: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yml") {
			files = append(files, citingFile{".github/workflows/" + e.Name(), runMakeRE})
		}
	}
	return files, nil
}
