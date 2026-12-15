// Package doctor checks that a generated project's setup still matches
// the guardrails gonext scaffolded into it.
package doctor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dennys-bd/gonext/core/config"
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

// Checks returns the checks gonext doctor runs after reading the project's
// settings, in output order. loadErr is what reading them returned.
func Checks(cfg config.Config, loadErr error) []Check {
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
			Run: func(ctx context.Context, _ string) error {
				if loadErr != nil {
					return errors.New("needs a readable " + project.ConfigFile)
				}
				return checkDatabase(ctx, cfg.Database)
			},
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

// Run reads root's settings and runs every check they do not skip, without
// stopping at a failure. Settings that cannot be read, or that name an unknown
// check, fail the first result, and then nothing is skipped.
func Run(ctx context.Context, root string) []Result {
	cfg, err := project.Load(ctx, root)
	return runAll(ctx, root, Checks(cfg, err), cfg.Doctor.Skip, err)
}

func runAll(ctx context.Context, root string, checks []Check, skip []string, loadErr error) []Result {
	settingsErr := loadErr
	if settingsErr == nil {
		settingsErr = validateSkip(checks, skip)
	}
	if settingsErr != nil {
		skip = nil
	}

	results := make([]Result, 0, len(checks)+1)
	results = append(results, Result{
		Check: Check{
			Name: "project settings",
			Fix:  "correct " + project.ConfigFile + "; if go is missing, run through make doctor",
		},
		Err: settingsErr,
	})
	for _, c := range checks {
		if slices.Contains(skip, c.Name) {
			results = append(results, Result{Check: c, Skipped: true})
			continue
		}
		results = append(results, Result{Check: c, Err: c.Run(ctx, root)})
	}
	return results
}

func validateSkip(checks []Check, skip []string) error {
	names := make([]string, 0, len(checks))
	for _, c := range checks {
		names = append(names, c.Name)
	}
	for _, s := range skip {
		if !slices.Contains(names, s) {
			return fmt.Errorf("%s: Doctor.Skip: unknown check %q: use %s", project.ConfigFile, s, strings.Join(names, ", "))
		}
	}
	return nil
}
