# gonext doctor — walkthrough

- Issue: #57
- Spec: docs/hive/specs/2026-12-14-gonext-doctor-design.md
- Plan: docs/hive/plans/2026-12-14-gonext-doctor.md
- Branch: hive/gonext-57-gonext-doctor-verify-a-scaffol

## What was built

`gonext doctor`, a CLI-native subcommand run from a generated project's root. It runs seven checks in order and prints `ok <name>` or `FAIL <name>: <detail>` with a `fix:` hint for each. It exits 1 when any check fails. The checks are agent files, make targets, git hooks, generated code, database, toolchain versions and bruno coverage. Generated projects get `make doctor` (`mise exec -- gonext doctor`), so the CLI reads mise's environment from its caller and never touches mise.

Files, in reading order:

1. `internal/doctor/doctor.go`: the `Check`/`Result` types, the ordered `Checks()` list and `RunAll`. Start here to see the whole command.
2. `cmd/scaffold/doctor.go`, `cmd/scaffold/main.go`: argument handling, project-root resolution, the report format and the exit code.
3. `internal/doctor/files.go`, `internal/scaffold/agents.go`: agent pointer files that point at `AGENTS.md`, and `make <target>` citations (backticked in `AGENTS.md`, `run: make …` in `lefthook.yml` and workflows) compared against the Makefile.
4. `internal/doctor/env.go`: the `runFunc` subprocess seam, the git hooks check (`git rev-parse --git-path hooks`), the `mise.toml` `[tools]` reader with the go/pnpm version comparison, and the pgx ping of `DATABASE_URL`.
5. `internal/doctor/generated.go`: wraps `generate.RunAll(…, true)` and `openapi.Check`, and joins their errors.
6. `internal/doctor/bruno.go`: parses each `.bru` request's method and URL and matches it against the OpenAPI path templates.
7. `templates/Makefile`, `templates/AGENTS.md` and their `golden/` mirrors: the `doctor` target and one paragraph pointing at it.

Deviations from the plan:

- `printReport` indents a failure's continuation lines under its name (`reportIndent`). The code review found that multi-line errors, from `errors.Join` and pgx's dial errors, broke the report's layout.
- `checkDatabase` maps `*pgconn.ParseConfigError` to the fixed message `DATABASE_URL is not a valid connection string`. The security review found that pgx redacts the password in parse errors only on a best-effort basis. `pgconn` is a subpackage of the pgx module that was already required, so `go.mod` is unchanged.
- `golden/` was synced by mirroring the two template edits by hand, not by `make golden`, which needs network access. `TestCopy_GoldenSnapshot` confirms the two trees match.

Risks:

- The generated-code check compiles and runs the project (`go tool wire diff`, `go run` of the OpenAPI runner). Running it takes seconds, and wire's and go's own output lands on stdout between the report lines. The spec's closed decision says this output "streams to stderr"; in fact `internal/exec.Run` sends it to stdout.
- The toolchain check reads pins only from `mise.toml`. A pin overridden in `mise.local.toml`, or written as an inline table (`go = { version = "…" }`), is reported as a mismatch.

## Open findings

All findings were LOW. Two were fixed (see Deviations). These remain open:

- Code review: the toolchain check ignores `mise.local.toml` overrides and inline-table pins (`internal/doctor/env.go`). The spec chose this as a known limit.
- Security review: the method, path and operationId from `docs/openapi.yaml` are printed without filtering in the bruno coverage failure (`internal/doctor/bruno.go`). A hostile document could embed terminal control codes.
- Security review: `gonext doctor` runs the project's own code through the generated-code check, the same as `make openapi-check` and `gonext generate --check` already do. Running it on an untrusted clone executes that clone's code.

## Done criteria not met

None that can be verified without Docker. The criterion "`make doctor` prints seven `ok` lines in `golden/` with Postgres up and hooks installed" is a manual check, listed below. Run here without them, five checks pass and git hooks and database fail as expected.

## Tests

`mise exec -- make test` passes: build, vet and `go test -race` over `./auth/... ./cmd/... ./core/... ./dbmigrate/... ./internal/... .`. In this environment `go` is on `PATH` only through mise, so a bare `make test` reports `go: command not found`.

Verified by running the built binary:

- In `golden/` with `DATABASE_URL` unset, the output has `FAIL database: DATABASE_URL is not set` and its fix line, and the exit code is 1.
- `gonext doctor extra` prints `usage: gonext doctor` and exits 1.
- In a scratch copy of `golden/`, the four `POST /users/login` requests were deleted and the `lint` target was removed. The output then has `FAIL bruno coverage: … POST /users/login (login-user)` and `FAIL make targets: Makefile has no target lint (cited by lefthook.yml), lint (cited by .github/workflows/ci.yml)`.

## Manual checks

1. Run `make install` at the repo root, so that `gonext` on `PATH` is this branch's build.
2. In `golden/`, run `make db-up`, then `make hooks-install`, then `make doctor`. Expect seven `ok` lines and exit code 0. `golden/` has no `.git` of its own, so the git hooks check and `make hooks-install` act on the enclosing repository's hooks directory.
3. With the database stopped (`make db-down`), `make doctor` shows `FAIL database: connecting to DATABASE_URL: …` with the hint `make db-up`. The password is never printed.

No UI changes, so no visual check.

Skipped steps: none. The repository has no CONTRIBUTING.md.
