// Package doctor checks that a generated project's setup still matches
// the guardrails gonext scaffolded into it.
package doctor

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dennys-bd/gonext/internal/project"
)

// Check is one setup or guardrail verification run against a project root.
type Check struct {
	Name string
	Fix  string
	Run  func(ctx context.Context, root string) error
}

// Result is the outcome of one Check; Err is nil when it passed or was skipped.
type Result struct {
	Check   Check
	Err     error
	Skipped bool
}

// Checks returns the checks gonext doctor runs, in output order.
func Checks() []Check {
	return []Check{
		{
			Name: "agent files",
			Fix:  "restore AGENTS.md, or re-add the pointer with gonext add agent <tool> --force",
			Run:  checkAgentFiles,
		},
		{
			Name: "make targets",
			Fix:  "add the target to the Makefile or update the file that cites it",
			Run:  checkMakeTargets,
		},
		{
			Name: "git hooks",
			Fix:  "make hooks-install",
			Run:  checkGitHooks,
		},
		{
			Name: "generated code",
			Fix:  "gonext generate, then make openapi",
			Run:  checkGenerated,
		},
		{
			Name: "database",
			Fix:  "run through make doctor (mise exec -- gonext doctor); if it still fails, make db-up",
			Run:  checkDatabase,
		},
		{
			Name: "toolchain versions",
			Fix:  "run through make doctor (mise exec -- gonext doctor), or mise install",
			Run:  checkToolchain,
		},
		{
			Name: "bruno coverage",
			Fix:  "add a .bru request under docs/bruno/ (see AGENTS.md, Bruno collection)",
			Run:  checkBruno,
		},
	}
}

// RunAll runs every check against root except those named in skip, without
// stopping at a failure. A skip name no check has is an error, and nothing runs.
func RunAll(ctx context.Context, root string, checks []Check, skip []string) ([]Result, error) {
	names := make([]string, 0, len(checks))
	for _, c := range checks {
		names = append(names, c.Name)
	}
	for _, s := range skip {
		if !slices.Contains(names, s) {
			return nil, fmt.Errorf("%s: doctor.skip: unknown check %q: use %s", project.ConfigFile, s, strings.Join(names, ", "))
		}
	}

	results := make([]Result, 0, len(checks))
	for _, c := range checks {
		if slices.Contains(skip, c.Name) {
			results = append(results, Result{Check: c, Skipped: true})
			continue
		}
		results = append(results, Result{Check: c, Err: c.Run(ctx, root)})
	}
	return results, nil
}
