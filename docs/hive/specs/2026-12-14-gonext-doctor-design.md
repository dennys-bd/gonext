# `gonext doctor` — design

Issue: #57 (sub-issue of #15). Extends no earlier spec.

`gonext doctor` is a CLI-native subcommand that checks a generated project's setup and guardrail coherence, the things `make check` (#49) does not cover because they are not code: agent files, Makefile targets the guardrails cite, installed git hooks, stale generated files, a reachable database, toolchain versions and Bruno coverage. It prints a pass/fail line per check with a fix hint per failure and exits non-zero when anything fails.

## Closed decisions

| Decision | Choice | Reason | Source |
|---|---|---|---|
| Placement | New `doctor` case in `cmd/scaffold/main.go`, logic in a new `internal/doctor` | CLI-native: every existing project benefits without re-scaffolding | task |
| Where it runs | Project root only, via `project.Root(cwd)`; no walk-up | Same rule as every other subcommand | user (standing rule) |
| mise | The CLI never runs, looks up or parses mise beyond reading `mise.toml` `[tools]` pins as text; it gets mise's environment from its caller (`make doctor` = `mise exec -- gonext doctor`) | Decided mise boundary: the CLI is mise-agnostic | user (standing rule) |
| Scope of v1 | Seven checks: agent files, cited make targets, git hooks, generated code fresh, database reachable, toolchain versions, Bruno coverage | Covers the issue and the two checks merged from #15 | user |
| Structural layer checks in the build loop (issue comment) | Out of this delivery; to be filed as its own issue | Scaffolded and on the code axis, not the setup axis | user |
| Missing mise environment | Database and version checks fail with the hint to run `make doctor`; no "skipped" state | A shell that does not see the pins is the setup problem doctor exists to report | user |
| Hooks directory | `git rev-parse --git-path hooks` | Correct in worktrees and with `core.hooksPath`; adds `git` to what the CLI expects on `PATH` | user |
| Bruno coverage | In v1, one direction only: every OpenAPI operation has at least one `.bru` request | Orphan `.bru` files are not flagged: `OpenAPI Spec.bru` calls `/openapi.json`, which is not in the document, so the reverse direction would fail on a fresh project | user + assumed (direction) |
| OpenAPI freshness | Included in the "generated code fresh" check alongside `generate --check` | One existing call, same drift class | assumed |
| Version match | Prefix match of the pin against the installed version; a pin of `latest` (or absent) passes | Pins may be partial (`1.26`) | assumed |
| Subprocess output of freshness checks | Left as is (streams to stderr) | A quiet mode would change `generate`/`openapi` interfaces; not needed yet | assumed |
| Mise installed check | Not included | Would require looking mise up, against the mise boundary; the version check covers the symptom | assumed |
| Output format | Plain text only, no `--json` | No consumer for structured output yet | assumed |
| Implementation approach | Flat check list with a `make doctor` template target (architect's approach A) | Reuses existing checkers in-process; keeps mise out of the CLI | user (via hive:architect recommendation) |

## Command line

```
gonext doctor
```

No flags and no positional arguments. Any argument prints `usage: gonext doctor` to stderr and exits 1. `usage()` in `cmd/scaffold/main.go` gains the line `       gonext doctor`.

No configuration keys are added or changed.

## Types

```go
// package doctor (internal/doctor)

// Check is one setup or guardrail verification run against a project root.
type Check struct {
	Name string                                       // short label, e.g. "git hooks"
	Fix  string                                       // fixed hint printed when Run fails
	Run  func(ctx context.Context, root string) error // nil on pass; error text carries the specific detail
}

// Checks returns the checks gonext doctor runs, in output order.
func Checks() []Check

// Result is the outcome of one Check.
type Result struct {
	Check Check
	Err   error
}

// RunAll runs every check against root without stopping at a failure.
func RunAll(ctx context.Context, root string, checks []Check) []Result
```

```go
// package scaffold (internal/scaffold/agents.go) — new accessor

// AgentPointerFiles returns the file paths, relative to a project root,
// of the agent instruction files that point at AGENTS.md.
func AgentPointerFiles() []string
```

`AgentPointerFiles` returns a hardcoded, sorted list next to `agentPaths`: `.cursor/rules/gonext.mdc`, `.github/copilot-instructions.md`, `CLAUDE.md`, `GEMINI.md`. It is not derived from `agentPaths`, which holds directories (`.claude`, `.cursor`) rather than the pointer files inside them.

Named constants in `internal/doctor`: `dbPingTimeout = 3 * time.Second`, `agentsDoc = "AGENTS.md"` (or reuse of the existing scaffold constant if exported).

## Checks

Order is the output order. Each line gives the `Name`, what `Run` verifies, the error detail on failure, and the `Fix`.

1. **agent files** — `AGENTS.md` exists at root; every file in `scaffold.AgentPointerFiles()` that exists contains the string `AGENTS.md`. Detail names the missing `AGENTS.md` or each pointer file that does not mention it. Fix: `restore AGENTS.md, or re-add the pointer with gonext add agent <tool> --force`.
2. **make targets** — collect every cited target: in `AGENTS.md`, backtick-quoted `` `make <target>` ``; in `lefthook.yml` and `.github/workflows/*.yml`, `make <target>` as the value of a `run:` key. A target name is letters, digits, `-` and `_`. Prose such as "make sure" is never a citation. Then then check each is defined as `^<target>:` in `Makefile`. Missing files among the three sources are skipped; a missing `Makefile` fails. Detail lists each missing target with the file that cites it. Fix: `add the target to the Makefile or update the file that cites it`.
3. **git hooks** — run `git rev-parse --git-path hooks` in root; the resulting directory (resolved against root when relative) has a `pre-commit` file containing `lefthook`. Detail distinguishes "git not found / not a git repository", "no pre-commit hook" and "pre-commit hook is not lefthook's". Fix: `make hooks-install`.
4. **generated code** — `generate.RunAll(ctx, root, true)`, then `openapi.Check(ctx, root)`; both are called even when the first fails, and the errors are joined. Their own error text already names the stale file. Both shell out to `go` (wire, `go run`), which the CLI already requires on `PATH`; outside mise a different system `go` may be used, which check 6 reports. Fix: `gonext generate, then make openapi`.
5. **database** — `DATABASE_URL` from the process environment; empty fails with detail `DATABASE_URL is not set`. Otherwise connect with pgx v5 and ping under `dbPingTimeout`. A value pgx cannot parse fails with the fixed detail `DATABASE_URL is not a valid connection string`, never echoing the string (pgx's redaction of the password in parse errors is best-effort). Fix: `run through make doctor (mise exec -- gonext doctor); if it still fails, make db-up`.
6. **toolchain versions** — read the `go` and `pnpm` keys under `[tools]` in `mise.toml` with a line reader (section header, `key = "value"` lines, `#` comments; stops at the next section). Compare against `go env GOVERSION` (with the `go` prefix stripped) and `pnpm --version`. A pin passes when the installed version equals it or starts with `<pin>.`; `latest` or an absent key passes; a tool not on `PATH` fails. A missing `mise.toml` fails. Detail lists each mismatch as `go: pinned 1.26.7, found 1.25.3`. Fix: `run through make doctor (mise exec -- gonext doctor), or mise install`.
7. **bruno coverage** — load operations with `openapi.Load(root)` and `Operations()`. Walk `docs/bruno/` for `*.bru` files, skipping `environments/`. From each file take the HTTP method block (`get`, `post`, `put`, `patch`, `delete`, `head`, `options` at line start followed by `{`) and its `url:` value; strip a leading `{{baseUrl}}` and any query string. An operation is covered when some request has the same method (case-insensitive) and the same number of path segments, every literal segment equal and every `{param}` segment matched by any non-empty segment. Detail lists each uncovered operation as `<METHOD> <path> (<operationId>)`. Fix: `add a .bru request under docs/bruno/ (see AGENTS.md, Bruno collection)`.

## Per-file behaviour

- **`cmd/scaffold/main.go`** — dispatches `doctor` to `runDoctor`; usage line added.
- **`cmd/scaffold/doctor.go`** (new) — `runDoctor(args []string) int`: rejects arguments, resolves the root with `project.Root`, calls `doctor.RunAll(ctx, root, doctor.Checks())`, and writes the report to stdout through a `printReport(w io.Writer, results []doctor.Result) (failed int)` helper: `ok   <name>` for a pass; for a failure `FAIL <name>: <err>`, with every further line of a multi-line error indented by five spaces, then `     fix: <Fix>`. A final line `<n> of <total> checks failed` appears when any failed. Exit 0 when all pass, 1 otherwise. Root resolution failure prints `error: …` and exits 1, like other subcommands.
- **`internal/doctor/doctor.go`** (new) — `Check`, `Result`, `Checks`, `RunAll`, constants.
- **`internal/doctor/files.go`** (new) — the agent files and make targets checks.
- **`internal/doctor/env.go`** (new) — the git hooks, database and toolchain versions checks, including the `mise.toml` `[tools]` reader. Subprocess calls go through a package-level `runFunc` variable so tests can substitute it, following `internal/openapi`.
- **`internal/doctor/bruno.go`** (new) — the Bruno coverage check: `.bru` request parsing and path-template matching.
- **`internal/doctor/generated.go`** (new) — the generated code check, wrapping `generate.RunAll` and `openapi.Check`.
- **`internal/scaffold/agents.go`** — gains `AgentPointerFiles`.
- **`templates/Makefile`** — gains `doctor` in `.PHONY` and a target `doctor: ## Check that this project's setup still matches its guardrails` with recipe `mise exec -- gonext doctor`.
- **`golden/`** — regenerated with `make golden` so `TestCopy_GoldenSnapshot` stays green.
- **`templates/AGENTS.md`** — one line under the toolchains or smoke-testing guidance pointing at `make doctor` as the setup health check (and `golden/AGENTS.md` via regeneration).

## Design references

None.

## Tests

- `printReport` prints `ok` lines for passes, `FAIL`+`fix` lines for failures, the summary line, and returns the failure count.
- `runDoctor` with any argument prints usage and returns 1; outside a project root returns 1.
- `RunAll` runs every check even after one fails and preserves order.
- agent files: passes on a tree with `AGENTS.md` and pointers that mention it; fails when `AGENTS.md` is missing; fails naming a pointer file that does not mention it; ignores pointer files that are absent.
- make targets: passes when every cited target exists; fails naming target and citing file when one is missing; tolerates absent `lefthook.yml` / workflows.
- git hooks: passes with a lefthook `pre-commit` at the path `git rev-parse` returns (relative and absolute); fails on missing hook, on a non-lefthook hook, and on a `git` error.
- `printReport` indents the continuation lines of a multi-line error.
- database: fails with `DATABASE_URL is not a valid connection string`, without the password, on a malformed URL;
- database: fails with `DATABASE_URL is not set` when empty; fails on an unreachable URL within the timeout (e.g. a closed local port).
- toolchain versions: exact match passes; prefix pin passes; `latest` passes; mismatch fails with pinned and found versions; tool missing fails; `[tools]` reader ignores comments and other sections.
- bruno coverage: an operation with `{id}` is covered by `{{stubId}}` and by a literal segment; method mismatch is not coverage; segment-count mismatch is not coverage; query strings and `{{baseUrl}}` are stripped; `environments/` is skipped; an uncovered operation is reported with method, path and operationId.
- generated code: both checkers are called when the first fails, and their errors are joined (via substituted functions).
- `AgentPointerFiles` returns exactly the four pointer files.
- `TestCopy_GoldenSnapshot` passes after the template change and regeneration.

## Done

- `go build`, `go vet` and `go test -race` over `./auth/... ./cmd/... ./core/... ./dbmigrate/... ./internal/... .` pass (`make test`).
- With a `gonext` built from this branch on `PATH` (`make install` at the repo root), in `golden/` with Postgres up (`make db-up`) and hooks installed (`make hooks-install`), `make doctor` prints seven `ok` lines and exits 0. Agent pointer files not selected at scaffold time are absent and pass.
- In `golden/`, running `gonext doctor` outside mise's environment (empty `DATABASE_URL`) prints `FAIL database: DATABASE_URL is not set` with the `make doctor` hint and exits 1.
- In a scratch copy of `golden/`, deleting every `.bru` whose request is `POST /users/login` (`users/Login.bru`, `users/Login (Invalid Credentials).bru`, `users/Login (New Password).bru`, `example/Login (Example Setup).bru`) makes `make doctor` report `POST /users/login (…)` as uncovered.
- Removing the `lint` target from a scratch copy's `Makefile` makes `make doctor` report `lint` as cited by `lefthook.yml` and `AGENTS.md`/CI.
- `gonext doctor extra` prints `usage: gonext doctor` and exits 1.

## Out of scope

- Build-time structural checks (layer import rules, handlers registered outside generated wiring) from the issue comment; to be filed as a separate issue.
- Flagging orphan `.bru` files that match no operation.
- Checking that mise itself is installed or activated.
- A `--json` output, a fast/slow split or a quiet mode for the freshness checkers.
- Auto-fixing anything: doctor only reports.
