package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dennys-bd/gonext/internal/openapi"
)

var (
	bruMethodRE = regexp.MustCompile(`(?m)^(get|post|put|patch|delete|head|options)\s*\{`)
	bruURLRE    = regexp.MustCompile(`(?m)^\s*url:\s*(\S+)`)
)

type bruRequest struct {
	method   string
	segments []string
}

func checkBruno(_ context.Context, root string) error {
	doc, err := openapi.Load(root)
	if err != nil {
		return err
	}
	reqs, err := bruRequests(filepath.Join(root, "docs", "bruno"))
	if err != nil {
		return err
	}
	var uncovered []string
	for _, op := range doc.Operations() {
		if !covered(op, reqs) {
			uncovered = append(uncovered, fmt.Sprintf("%s %s (%s)", op.Method, op.Path, op.OperationID))
		}
	}
	if len(uncovered) > 0 {
		return fmt.Errorf("operations with no .bru request: %s", strings.Join(uncovered, "; "))
	}
	return nil
}

func bruRequests(dir string) ([]bruRequest, error) {
	var reqs []bruRequest
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "environments" {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(p) != ".bru" {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if req, ok := parseBru(data); ok {
			reqs = append(reqs, req)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading docs/bruno: %w", err)
	}
	return reqs, nil
}

func parseBru(data []byte) (bruRequest, bool) {
	m := bruMethodRE.FindSubmatch(data)
	u := bruURLRE.FindSubmatch(data)
	if m == nil || u == nil {
		return bruRequest{}, false
	}
	path := strings.TrimPrefix(string(u[1]), "{{baseUrl}}")
	path, _, _ = strings.Cut(path, "?")
	return bruRequest{method: strings.ToUpper(string(m[1])), segments: splitPath(path)}, true
}

func covered(op openapi.Operation, reqs []bruRequest) bool {
	template := splitPath(op.Path)
	for _, r := range reqs {
		if r.method == op.Method && segmentsMatch(template, r.segments) {
			return true
		}
	}
	return false
}

func segmentsMatch(template, got []string) bool {
	if len(template) != len(got) {
		return false
	}
	for i, seg := range template {
		if strings.HasPrefix(seg, "{") && strings.HasSuffix(seg, "}") {
			if got[i] == "" {
				return false
			}
			continue
		}
		if seg != got[i] {
			return false
		}
	}
	return true
}

func splitPath(p string) []string {
	return strings.Split(strings.Trim(p, "/"), "/")
}
