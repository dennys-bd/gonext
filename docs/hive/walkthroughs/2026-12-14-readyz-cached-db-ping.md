# Walkthrough: /readyz cached DB ping

- **Issue:** #116
- **Spec:** none (bounded path: the approved `Design:` paragraph is the plan)
- **Plan:** none (bounded path)
- **Branch:** `hive/gonext-116-readyz-cached-db-ping-now-circ`
- **Follow-up:** #120 (circuit breaker around database calls, consumed by `/readyz`)

## What was built

`GET /readyz` no longer pings the database on every request. It serves the result of the last ping and refreshes it at most once per `READYZ_CACHE_TTL` (default `5s`). A mutex held across the ping makes it single-flight. The ping runs on a context detached from the request with the existing 2 s timeout, so a client that disconnects cannot leave a cancellation error in the cache. Since a probe now costs a memory read, `/readyz` is exempt from the per-IP rate limiter, like `/healthz`.

Read in this order:

1. `templates/backend/internal/presentation/api/readyz.go`: `cachedPing` and its `check()`. `RegisterReadyz` now takes a `ttl`.
2. `templates/backend/internal/presentation/api/readyz_test.go`: a counting fake pinger, plus tests for ping-once-within-TTL, ping-again-after-TTL, concurrent cold probes sharing one ping, and a cached 503 that holds until the TTL passes.
3. `templates/backend/internal/config/config.go` and `config_test.go`: `ReadyzCacheTTL` (`READYZ_CACHE_TTL`, `envDefault:"5s"`, `validate:"gt=0"`), with tests for the default and a rejected `0s`.
4. `templates/backend/internal/presentation/api/providers.go`, `templates/backend/wire_gen.go`, `templates/backend/internal/openapi/wire_gen.go`: the provider takes `config.Config` and passes the TTL.
5. `templates/backend/internal/presentation/api/server.go` and `server_test.go`: `/readyz` added to `SkipPaths`. The test now asserts the exemption where it used to assert a 429.
6. `templates/mise.toml`: a commented `READYZ_CACHE_TTL` entry.
7. `roadmap.md`: the Health Probes and Security Baseline rows describe the cached ping and the exemption.
8. `golden/`: regenerated with `make golden`.

Deviations from the design:

- The cached-failure test uses a 500 ms TTL and a 600 ms sleep instead of 50/80 ms, following the code review's LOW note about CI flakes under `-race`.
- `make golden` also bumped `golden/go.mod`/`go.sum`. That drift is unrelated to this change, and both files are excluded from the drift test, so they were reverted to `main`.

Risks:

- During the ≤2 s a ping holds the lock on a hung database, probes queue behind it. See Open findings.

## Open findings

- **[LOW, security]** `readyz.go:35-36` with `server.go:39`. While a database ping hangs (up to 2 s per TTL window), a flood of `/readyz` requests now passes the rate limiter and each one waits on the mutex, holding an HTTP goroutine and connection. No database resource is held, and the exposure is about the same as the already-exempt `/healthz`. The possible fix is `TryLock`, serving the last result (or 503 when there is none yet) while a ping is in flight. That would change the approved behaviour, where concurrent probes wait for the fresh result, so it is left for a deliberate decision.

## Done criteria not met

None. Each promise of the `Design:` paragraph is covered by a test in `readyz_test.go`, `config_test.go` or `server_test.go`, and `golden/` is in sync (`TestCopy_GoldenSnapshot`):

- cached ping, at most one ping per TTL, single-flight across concurrent probes;
- a failure is cached until the TTL passes;
- `READYZ_CACHE_TTL` defaults to 5 s and rejects `0s`;
- `/readyz` is exempt from the rate limiter;
- `roadmap.md` and `templates/mise.toml` are updated.

## Tests

- `make test` (repo root, includes `TestCopy_GoldenSnapshot`): green.
- `cd golden && go test -race ./backend/...` (Postgres-backed packages included): green.

## Manual checks

1. In `golden/`, run the backend with Postgres up (`make dev` or `go run ./backend/cmd/server`).
2. `curl -i localhost:8080/readyz` returns `200 {"status":"ok"}`.
3. Stop Postgres (`docker compose stop postgres`). Within about 5 s, `/readyz` returns `503 {"status":"unavailable"}`.
4. Start Postgres again. Within about 5 s, `/readyz` returns `200`.
5. Hammer `/readyz` (e.g. `for i in $(seq 100); do curl -s -o /dev/null -w '%{http_code}\n' localhost:8080/readyz; done`). No `429` appears, and the Postgres logs show no per-request pings.
