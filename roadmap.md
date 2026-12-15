# Architecture & Design Reference

This document describes gonext's architecture **as designed** — what each component is, which technology it uses, and why. For the product vision and the full feature-pack catalog, see [README.md](./README.md).

gonext's scope was set by benchmarking against **create-t3-app**, **Buffalo** (gobuffalo.io), **Encore.dev** and **RedwoodJS** — the frameworks that overlap with its scaffolding-CLI + pluggable-stack philosophy. None of them combine Go + Next.js + AI-agent guardrails the way this design does, but each covers ground worth borrowing from.

**It does not track status.** What is built, what is in flight, and what is next all live on the project board:

**→ [gonext project board](https://github.com/users/dennys-bd/projects/6)**

Work is filed as issues in this repository and grouped there by label:

| Label | Covers |
|---|---|
| [`core-foundation`](https://github.com/dennys-bd/gonext/issues?q=is%3Aissue+label%3Acore-foundation) | Components from *Core Foundations* below that are still to build. |
| [`framework-gap`](https://github.com/dennys-bd/gonext/issues?q=is%3Aissue+label%3Aframework-gap) | Gaps found by comparing gonext against create-t3-app, Buffalo, Encore.dev and RedwoodJS. |
| [`tech-debt`](https://github.com/dennys-bd/gonext/issues?q=is%3Aissue+label%3Atech-debt) | Tracked debt and open questions against what already ships. |

---

## Core Foundations (Always Included)

Every generated project gets all of these, regardless of which feature packs were selected. Rows describe the intended design; the board says which are live.

| Component | Technology | Description |
|---|---|---|
| **Backend Framework** | [Echo](https://echo.labstack.com/) + [Huma v2](https://huma.rocks/) | Fast Go HTTP router with automatic OpenAPI 3.1 schema generation and runtime validation. Default engine for the REST tier of the API Protocol Layer — see *API Protocol Layer* below for GraphQL/gRPC alternatives. |
| **Server Lifecycle** | `signal.NotifyContext` | Graceful shutdown with connection draining on SIGTERM/SIGINT (`templates/backend/main.go`). |
| **Configuration** | Typed Config + `mise` `[env]` layers | Centralized type-safe environment configuration (`caarlos0/env` into `config.Config`) read from real environment variables only — the server and the `gonext` CLI never read a file. Locally the variables come from `mise`, in three layers that merge per key: `mise.toml` (every variable, its dev default, its documentation — the schema), `mise.test.toml` (only what the test environment changes; `make test` selects it with `MISE_ENV=test`) and gitignored `mise.local.toml` (personal overrides and secrets, delivered as a committed `mise.local.toml.example` that states what must be set locally and copied by `gonext init`). No `.env`. Staging and production are deployments that set real variables — no file. |
| **Logging & Correlation** | `core/logging`, over standard `log/slog` | Structured logging, JSON or text. Every generated backend mounts `github.com/dennys-bd/gonext/core/logging` from `api.NewEcho`: `RequestID` reuses a valid inbound `X-Request-ID` or generates one and stores it in the request context, the logger adds it to every record logged with that context, and `RequestLogger` writes one access line per request with the status the client received and its address. |
| **Database Layer** | PostgreSQL, MySQL or SQLite (chosen at `gonext init`) + [Bun](https://bun.uptrace.dev/) ORM | Each project is built for one database, recorded in `gonext.go`. `backend/internal/database` opens it through one `connect_<database>.go` (pgxpool, go-sql-driver/mysql or cgo-free modernc.org/sqlite) behind the circuit-breaker connector. Migrations are `dbmigrate.Operations`, rendered per dialect at migrate time; `gonext makemigrations` writes the next one from the Bun models. |
| **Schema Migrations** | `dbmigrate` (published, over Bun's `migrate` tables) | Hand-written Go migrations living with the domain that owns them — `backend/<domain>/migrations/<NNNN>_<name>.go`, one four-digit sequence per domain — registered from `init()` via `github.com/dennys-bd/gonext/dbmigrate`, which derives domain/version/name from the file path and orders every migration topologically from same-domain sequence plus declared `dbmigrate.After(domain, version)` dependencies. Applied via `gonext migrate` — a CLI-native subcommand (`internal/migrate`) that materializes a temp runner importing every `backend/*/migrations/` directory rather than vendoring a `backend/cmd/migrate` binary. Bookkeeping is Bun's `bun_migrations` table with `<domain>/<NNNN>` names; `Migrator.Migrate` is never used because its name order ignores dependencies. Not `goose`/`golang-migrate`. |
| **Authentication & RBAC** | Argon2id + opaque cookie sessions + role/permission data | The `users/` track (`templates/backend/users/`): accounts, Argon2id password hashing, opaque `HttpOnly` cookie sessions stored as SHA-256 digests (`SessionIssuer`), email confirmation, password reset, and `Identity.HasRole`/`HasPermission` over a `role_permissions` join resolved in the same query that validates the session. Seven endpoints under `/users`. Registration rejects a taken email with `409` (uniqueness enforced by the DB constraint, so concurrent registrations cannot both win); `POST /users/password-reset` stays enumeration-safe. Ships a no-op `Notifier` (real mail is the Transactional Email pack's job). JWT/mobile sessions are deliberately out of scope — `SessionIssuer` is shaped so one can satisfy it later. |
| **Auth Foundation** | `core/httpauth`: auth middleware + identity context injection | Huma middleware, published as `github.com/dennys-bd/gonext/core/httpauth` and mounted from `api.NewHumaAPI`, enforcing the requirement each operation declares in its OpenAPI `Security` field (`auth.Required`, `RequireRole`, `RequirePermission`, `Optional`) and injecting the resolved `Identity` into the handler's context, read through `httpx.Register`'s `*httpx.Ctx`. An operation declaring nothing never has its credential read, so public routes cost no lookup and a stale cookie cannot block re-login. `GET /users/me` and `POST /users/logout` are guarded by it; `POST /stubs` is the example track's reference. A `forbidigo` rule forbids bare `huma.Register` so no endpoint can bypass the wrapper. |
| **Auth Provider Abstraction** | Swappable provider interface (Clerk / Supabase / Auth0 adapters) | The provider contract ships in gonext's core library as `github.com/dennys-bd/gonext/core/auth` (`core/auth/`), holding `Identity`, the `Resolver` port, the rule helpers and the context accessors. gonext is a single module under a single version, so the CLI a developer runs and the library their project imports are the same artifact at the same `vX.Y.Z`; `core/auth` imports stdlib only, so taking that dependency compiles none of the CLI's own tree. Generated projects import it rather than vendoring it, so a third-party adapter — Clerk, Supabase, Auth0 — can ship as an installable module compiled against a stable type; a scaffolded port could not be implemented from outside the project at all. Swapping provider is a two-line change to `users.ProvideSessionIssuer`/`users.ProvideResolver` in `backend/wire.go`. `gonext init` pins the contract version the CLI was built against. |
| **Health Probes** | `/healthz` & `/readyz` | Liveness and readiness endpoints. A circuit breaker gates every database connection (`DB_BREAKER_THRESHOLD` consecutive failures, default 5, open for `DB_BREAKER_OPEN_TIMEOUT`, default 10s, then one probe) and answers `503` while open; `/readyz` reports not ready while it is open, and otherwise serves a cached database ping (`READYZ_CACHE_TTL`, default 5s), which keeps an idle server honest. |
| **Frontend Framework** | [Next.js](https://nextjs.org/) (App Router) | Modern React 19 + TypeScript frontend with Server Components and Mantine UI. |
| **Contract Sync & Reverse URLs** | `@hey-api/openapi-ts` (bundled fetch client) | Auto-generated TypeScript types and type-safe reverse API URL client (`api.users.getById({ params: { id } })`), eliminating hardcoded URL strings. REST-tier client; GraphQL/gRPC tiers use their own codegen — see *API Protocol Layer* below. |
| **Frontend-Backend Integration** | Typed API client + data-fetching layer | Typed frontend API client wired into a data-fetching layer, with environment-based API base URL handling across dev/CI/prod. Carries identity through the typed client. |
| **Integration & API Testing** | `testcontainers-go`, Bruno | Integration tests against the project's database (the Compose `db` service for Postgres and MySQL, a file under `data/` for SQLite) and API smoke tests (`make smoke`) against the full `docs/bruno/` request collection. |
| **E2E Testing** | Playwright | Full-stack browser E2E testing. |
| **Agent Guardrails (Claude)** | `CLAUDE.md`, `.claude/`, `mise` | Claude Code's pointer file and its executable configuration (branch-guard hook, `new-branch` skill), scaffolded when `claude` is selected at `gonext init --agents` or added later with `gonext add agent claude`. The guardrail prose itself is not here — see the next row. |
| **Agent Guardrails (Codex/other)** | `AGENTS.md` + per-tool pointers | The single tool-neutral guardrail document every generated project gets (`templates/AGENTS.md`): pinned toolchains, architecture boundary rules, Bruno/smoke/OpenAPI sync rules. Codex reads it natively; Cursor (`.cursor/rules/gonext.mdc`), Copilot (`.github/copilot-instructions.md`), and Gemini (`GEMINI.md`) get a selectable few-line pointer at it. Ownership is a compile-time map in `internal/scaffold` (`agentPaths`), not a directory convention. |
| **Bruno Request Collection** | `docs/bruno/` | Executable Bruno API request files (happy path + error cases per endpoint), doubling as the project's smoke test via `make smoke`. |
| **Spec-Driven Docs Tree** | `docs/gonext/{specs,plans}` | Structured architecture specifications and task breakdown plans, following this repo's own spec-driven workflow. |
| **Developer Ergonomics** | `mise`, `Makefile`, Docker Compose | `mise` owns toolchains, never dependencies: `mise.toml` pins runtimes and package managers (`go`, `node`, `pnpm`; `python` + `uv` when the Python bridge lands), the `gonext` CLI, and standalone dev binaries (`golangci-lint`, `gitleaks`, `lefthook`, `bru`); libraries and in-module Go tools (`wire`, `govulncheck`) stay in `go.mod` / `package.json`. The `gonext` CLI is mise-agnostic — it only needs `go` and `pnpm` on `PATH` — while the `Makefile`, `lefthook.yml` and CI wrap every command, `gonext` included, in `mise exec --` so the pinned toolchain applies where the shell hook never fires (agents, IDE-run git hooks, CI). Host prerequisites for a new project are therefore `mise` and Docker. |
| **Continuous Integration** | GitHub Actions (`templates/.github/workflows/ci.yml`) | CI workflow running backend & frontend tests, smoke tests, linting, and type checking on every push/PR. |
| **Static Analysis** | `golangci-lint` (`.golangci.yml`) + `govulncheck` (`make vulncheck`) | Go linting and known-vulnerability scanning, alongside `tsc --noEmit` / ESLint on the frontend side (see `make check` in README.md). |
| **Pre-commit & Secret Scanning** | `lefthook` + `gitleaks` (`.gitleaks.toml`) | Pre-commit hooks running formatting, lint, and secret scanning before a commit lands. |
| **Security Baseline** | `core/security`: response headers, in-process per-IP rate limiter | Every generated backend mounts `github.com/dennys-bd/gonext/core/security` from `api.NewEcho`: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer` and a `default-src 'none'` CSP on every response (the CSP is skipped on Huma's `/docs`, which loads its reference UI from a CDN), plus HSTS wherever `config.IsRelaxedEnv` is false — the same rule that sets the session cookie's `Secure` attribute. A token-bucket limiter over Echo's memory store (`RATE_LIMIT_RPS`/`RATE_LIMIT_BURST`, `/healthz` and `/readyz` exempt, since a probe is a memory read) answers `429` as `application/problem+json`, keyed by client IPv4 address or IPv6 /64; `TRUSTED_PROXIES` lists the CIDRs whose `X-Forwarded-For` is honoured, and an empty list means the TCP peer is the client. Per process by design — Feature Pack D's distributed limiter swaps the store through Echo's `RateLimiterStore`. No CORS: the frontend relays every call through Next's server, so the browser never reaches Go. |
| **Scaffolding CLI — init** | `cmd/scaffold`, `gonext init` | Generates a new project from `templates/`: prompts for a slug, copies + substitutes the template tree, runs `go mod init`/`tidy` and `pnpm install`, asks for the database (`--database=postgres|mysql|sqlite`) and copies only the files that database owns. Verified byte-for-byte against the committed, runnable `golden/` dev tree via the golden-snapshot test (`cmd/scaffold/copy_golden_test.go`) — `golden/` is regenerated with `make golden` (`cmd/golden`), which backs up any existing tree first. |
| **Scaffolding CLI — add & dev-loop generators** | `gonext add`, `gonext generate *`, `gonext doctor` (*CLI Commands* below) | Retrofitting a feature pack post-init, and the repeated day-to-day generators (migration, resource, worker, page, wire refresh, doctor). |
| **Backend Live-Reload** | `gonext dev` (`internal/dev`) | Watches `backend/` for `.go` changes and rebuilds/restarts the server automatically during `make run`, closing the local-dev hot-reload gap versus frameworks like Buffalo. Implemented as a `gonext` CLI subcommand rather than a vendored third-party watcher (`air`), so no generated project depends on or configures one; also regenerates `backend/main.go` from its canonical template before every build. |
| **Production Containerization** | Multi-stage `Dockerfile`s (backend + frontend) | Production-grade multi-stage Docker builds for backend and frontend, with `make` targets and CI updated to build/run via Docker instead of host toolchains. `mise` never enters an image: build stages use the official `golang:<ver>` / `node:<ver>` images (the version duplicated from `mise.toml` is accepted), and the runtime stage carries only the binary and real environment variables. Feeds directly into the Deployment Target feature pack (README.md), which selects the deploy target on top of these images. |

---

## API Protocol Layer (Two-Tier, Pluggable)

Core, not a Feature Pack — every generated project needs *some* way for the client tiers to talk to Go, so unlike the Feature Packs in README.md there is no `none` option here, only a choice of engine per tier. REST (Huma) is the default; GraphQL and gRPC are alternate engines swapped in at scaffold time.

```mermaid
flowchart TD
    subgraph Tier1["Tier 1: Client to Next.js BFF"]
        Browser["Browser (Mantine UI)"]
        Mobile["Mobile (Expo)"]
    end

    subgraph Next["Next.js Presentation & BFF Layer"]
        BFF_REST["REST Route Handlers / RSC"]
        BFF_GQL["GraphQL Client / Route Handler"]
    end

    subgraph Tier2["Tier 2: Next.js to Go Backend"]
        Go_REST["Echo + Huma v2 (REST / OpenAPI 3.1)"]
        Go_GQL["gqlgen (GraphQL Schema-First)"]
        Go_GRPC["Connect-RPC / gRPC (Protobuf over HTTP/2)"]
    end

    Browser & Mobile -->|"REST or GraphQL"| Next
    BFF_REST & BFF_GQL -->|"REST, GraphQL, or gRPC"| Go_REST & Go_GQL & Go_GRPC
```

| Boundary | Supported Protocols | Backend Engine | Client SDK |
|---|---|---|---|
| Frontend → Next.js (Tier 1) | REST | Next.js App Router / Server Actions | `fetch` / TanStack Query |
| Frontend → Next.js (Tier 1) | GraphQL | Next.js Route Handler | GraphQL Codegen + Urql / Apollo |
| Next.js → Go (Tier 2, Default) | REST | Echo + Huma v2 | `@hey-api/openapi-ts` (bundled fetch client) |
| Next.js → Go (Tier 2) | GraphQL | [gqlgen](https://gqlgen.com/) | Typed GraphQL client / `graphql-request` |
| Next.js → Go (Tier 2) | gRPC | [Connect-RPC](https://connectrpc.com/) / gRPC-Go | `@connectrpc/connect-web` |

The scaffolding CLI prompts for this (see *Scaffolding CLI Design Concept* below) as two independent choices, since the two tiers can mix (e.g. REST to the browser, gRPC internally between Next.js and Go).

---

## Scaffolding CLI Design Concept

When generating a new repository from this template, the scaffolding tool (`cmd/scaffold`) executes the following steps:

1. **Interactive Prompt**:
   ```text
   ? Project Name: my-saas-app
   ? Go Module Name: github.com/my-org/my-saas-app
   ? Choose Client -> Next.js Protocol (Tier 1):
     > [1] REST (App Router + Server Actions - Recommended)
       [2] GraphQL (GraphQL Route Handler + Codegen)
   ? Choose Next.js -> Go Protocol (Tier 2):
     > [1] REST (Echo + Huma OpenAPI 3.1 - Recommended)
       [2] gRPC / Connect-RPC (High-Speed Protobuf over HTTP/2)
       [3] GraphQL (gqlgen Schema-First)
   ? Choose Background Worker Engine:
     > [1] None (API Only)
       [2] PostgreSQL River (Recommended Lean - Zero Extra Infra; requires --database=postgres)
       [3] Machinery (Multi-Broker Task Queue: Redis / RabbitMQ)
       [4] Watermill (Event-Driven: Kafka / RabbitMQ / PubSub)
   ? Enable Transactional Email (Resend/SMTP + Mailpit)? [Y/n]
   ? Enable S3/R2 Blob Storage (+ MinIO)? [Y/n]
   ? Enable Redis Caching & Rate Limiting? [Y/n]
   ? Enable Sentry Observability? [Y/n]
   ? Enable Graphify Knowledge Graph (AI agent codebase indexer)? [Y/n]
   ? Include Next.js Admin Dashboard (/admin)? [Y/n]
   ? Include Mobile App (Expo / React Native)? [Y/n]
   ? Choose Deployment Target:
     > [1] None (deploy pipeline handled outside the template)
       [2] Docker Compose (prod)
       [3] Fly.io
       [4] Render
       [5] Kubernetes manifests
   ```
2. **File & Dependency Pruning**:
   - Strips unselected packages from `backend/internal/`.
   - Strips unselected route groups from `frontend/src/app/`.
   - Dynamically constructs `docker-compose.yml` with only selected companion containers.
   - Updates `go.mod` and `package.json` to purge unused dependencies.
3. **Module Initialization**:
   - Replaces module paths and package names across all files.
   - Copies `mise.local.toml.example` to the gitignored `mise.local.toml`.
   - Prints the next steps (`mise install`, `make db-up && make migrate`, `make hooks-install`) — the database bootstrap needs the project's `mise` environment, which `init` runs outside of.

---

## CLI Commands: Scaffold-Time vs. Dev-Loop

The CLI has two distinct command families. **Scaffold-time** commands run once, at project generation (*Scaffolding CLI Design Concept* above) — they select feature packs and prune dead code. **Dev-loop** commands run repeatedly throughout the project's life, after generation, and are how the CLI keeps paying for itself day to day.

Dev-loop commands own their logic; `make`, lefthook and CI are callers of the CLI, never a second copy of the command.

Scaffold-time is `gonext init` — the prompt flow above, plus pruning and the first migration. `gonext add <pack>` belongs to the same family, retrofitting a pack onto an already-generated project; `gonext add agent <tool>…` is its first member, layering a tool's pointer files onto a project scaffolded without them (refusing to overwrite an existing file unless `--force` is given).

Dev-loop is `gonext migrate`, `gonext dev`, `gonext generate migration <domain> <name>`, `gonext generate page <route> <operationId>`, `gonext resource create <domain> <name> [field:type…]`, `gonext routes`, and `gonext generate`/`gonext generate --check` today — the last two run (or check) every codegen step a project has, wire today. `gonext generate migration <domain> <name>` writes the next-numbered migration skeleton into a domain. `gonext generate page <route> <operationId>` writes a Next.js route wired to one contract operation. `gonext resource create <domain> <name> [field:type…]` writes a tested CRUD slice — entity, service, adapters, handlers, migration and Bruno requests — into an existing domain. `gonext resource edit <domain> <name>` edits that slice later — fields across every layer, indexes and constraints in one migration per run — by finding each touchpoint in the type-checked syntax of the domain's packages (`golang.org/x/tools/go/packages`) rather than re-rendering templates, so code the developer has since reshaped is edited in place or refused, never overwritten. `gonext routes` lists the contract's operations, their client call names, and the `frontend/app` routes that use them. `gonext migrate <domain>/<version>` brings one domain to one version in either direction (`<domain>/zero` meaning none of it applied), confirming a non-empty rollback unless `--yes`. The rest of the generator set — worker, doctor — is tracked on the board rather than inventoried here.

### `gonext.go`

`gonext.go` sits at a generated project's root and is to gonext what `settings.py` is to Django: the file the developer, or their agent, edits to configure the project. It marks the directory as a gonext project, which is what every subcommand checks before doing anything. Its fields are defined by `core/config`, so a misspelled one does not compile.

**Why Go:** typed fields and editor completion, and room for settings a data format can only name, such as an auth provider. The CLI reads it by compiling that one package and running a small program that prints it, so it must not import the project's other packages: it has to load while they are broken. Today only the CLI reads it (`makemigrations`, `resource create`, `resource edit`, `doctor`); the server's own settings are #135.

**What may go in it:** a field arrives in the same change as the code that reads it. Never a secret: the file is committed.

**Layout:** facts about the project sit at the top level (`Database`). A command's preferences sit in a field named after the command (`Resource.Auth`, `Doctor.Skip`), and a flag always wins over them.

**What stays elsewhere:**

| Fact | Home |
|---|---|
| gonext version | `go.mod` |
| Environment variables, secrets, ports | `mise`'s `[env]` locally, real variables in a deployment |
| Agent tooling in use | The pointer files on disk |
| Runtime feature flags | The application |
| Which files a generator wrote | State rather than settings, so never this file |
| OpenAPI document path | Fixed at `docs/openapi.yaml` |

---

## Published Contract Candidates

A third code-placement category alongside *scaffoldable* (`templates/`) and *CLI-native* (`cmd/` + `internal/`): a small, stable port published in gonext's own module that generated projects **import** rather than vendor, so an implementation can be written outside any single project. See `AGENTS.md`, *Where does a new feature's code go?*.

The first one, `core/auth` (`github.com/dennys-bd/gonext/core/auth`), is built — see *Auth Provider Abstraction* in *Core Foundations* above. It is a package of the single gonext module rather than a separately versioned one: gonext publishes one version covering both the CLI and the library. `httpx` (`github.com/dennys-bd/gonext/core/httpx`) is the second — see *`httpx` is published* below, which is also the one place the sequencing rule is deliberately not followed. `dbmigrate` is the third, published for a different reason than the bar below: it is runtime code every generated project needs, and epic #37's runtime module is where such code is headed, so publishing it now beats extracting it from every scaffold later. It is the first published package with a third-party dependency (Bun). `core/security` is the fourth and was the first under `core/`, the directory epic #37's runtime module is taking shape in; `auth` started at the repository root and moved there later. `core/httpauth`, the middleware enforcing the `auth` contract, is kept apart from it so that a provider never compiles Huma. `core/config`, the fields of `gonext.go`, is published for the same reason as `dbmigrate`: every generated project compiles against it.

**The bar:** a port with at least two plausible implementations, *one of which someone outside this repo might write*. The second clause does all the work. A scaffolded port lands at `<project>/backend/internal/…`, giving every generated project a structurally identical but distinct type at an `internal`-sealed import path — so no external implementation can exist at all. Publishing is justified only when that is the actual constraint, not merely when an interface looks reusable.

**The sequencing rule:** publish a port only once its *second* implementation actually exists. `auth` earns it because Clerk, Supabase and Auth0 are real, external and inevitable, so its shape is observed rather than guessed. A port with one implementation is a guess dressed as an abstraction — and unlike scaffolded code, a published contract cannot be withdrawn without breaking consumers. Every contract published is a permanent semver commitment from a repo currently at v0.

Candidates that clear the bar and are queued for publishing are tracked on the board. What stays here is the set of **settled decisions** — the ports deliberately *not* published, and the one waiting on something else — because those are what stop the same proposals coming back.

| Candidate | Verdict | Why |
|---|---|---|
| **PasswordHasher** | **No** | Argon2id, bcrypt and scrypt exist, but nobody ships third-party hasher adapters. An internal seam, not a contract. |
| **Repositories / `Store`** | **No** | Publishing these means publishing the users track's schema. That is coupling, not a contract. |
| **Tracing, metrics, logging** | **No — the contract already exists** | OpenTelemetry and `log/slog` *are* the published contracts. A `gonext/observability` port would reinvent them with fewer users. The best contract is frequently one someone else already published. This rejects a *port*: `core/logging` is published as runtime code over `log/slog`, and defines no logger interface. |
| **API protocol layer, deployment targets** | **No** | Engine choices and static manifests. No runtime seam to abstract. |
| **OAuth** | **Already covered** | Another `auth.Resolver`, or a sibling port inside `core/auth`. No new module needed. |
| **Transactor** (`internal/database`) | **Conditional** | The transaction-boundary port is genuinely generic across Bun, pgx and sqlc. But nobody outside writes a transactor for someone else's project, so it fails the second clause of the bar. Revisit only if multi-backend support actually materialises. |

### `httpx` is published

`httpx` — the `huma.Register` wrapper handing handlers a `*httpx.Ctx`, and the `Group` carrying a track's path prefix, OpenAPI tag and error policy — is a published package of this module, not scaffolded into generated projects.

It was originally scaffolded, and this section previously recorded the publication as deferred until feature packs became installable modules rather than generated code. That deferral was lifted ahead of its own trigger: the reason to publish does not actually depend on the plugin system existing yet, only on the intent to have one. A scaffolded `httpx` is a structurally identical but *distinct* type at an `internal`-sealed path in every generated project, so a third-party feature pack — a Redis rate limiter, a background worker's admin routes — cannot mount an endpoint at all. That is the same constraint publishing `auth` solved, and it is unfixable from outside a project by construction rather than by omission.

Two costs are accepted deliberately, and both are real:

- **A published contract pinned to the API protocol engine.** `httpx` imports Huma. `core/auth` is stdlib-only precisely so a consuming project compiles none of this repo's dependency tree, and `httpx` does not have that property. A Huma major version becomes a gonext major version.
- **The bar above is not met on its own terms.** The rule is that a port earns publication once its second implementation exists and someone outside the repo might plausibly write one. `httpx` has one implementation, so this is published on an architectural argument rather than an observed shape — the one deliberate exception to the sequencing rule, made because the alternative is not a worse abstraction but no extension point at all.

It lives at `core/httpx`, a package of the root module like `core/security`, ahead of epic #37's split. When `core/` becomes a separately tagged module, `github.com/dennys-bd/gonext/core/httpx` stays the import path, so generated projects change a `go.mod` requirement rather than their imports. `core/auth`, which `core/httpx` imports, is already under `core/` and moves with it.
