// Package doctor checks that a generated project's setup still matches
// the guardrails gonext scaffolded into it.
package doctor

import "context"

// Check is one setup or guardrail verification run against a project root.
type Check struct {
	Name string
	Fix  string
	Run  func(ctx context.Context, root string) error
}

// Result is the outcome of one Check; Err is nil when it passed.
type Result struct {
	Check Check
	Err   error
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

// RunAll runs every check against root without stopping at a failure.
func RunAll(ctx context.Context, root string, checks []Check) []Result {
	results := make([]Result, 0, len(checks))
	for _, c := range checks {
		results = append(results, Result{Check: c, Err: c.Run(ctx, root)})
	}
	return results
}
