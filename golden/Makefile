# Every toolchain command runs through `mise exec --` so the pinned tools and
# the [env] from mise.toml apply even where mise's shell hook never fires: an
# agent's shell, a git hook run by an IDE, CI. Docker is a host prerequisite,
# not a mise tool, so `docker compose` runs bare. See AGENTS.md "Toolchains".
.PHONY: run build test vet tidy migrate makemigrations openapi openapi-check smoke lint vulncheck db-up db-down frontend-dev frontend-build frontend-test frontend-lint frontend-typecheck frontend-audit secrets-scan hooks-install doctor

# A SQLite project has no docker-compose.yml: its database is a file under data/.
HAS_DB_CONTAINER := $(wildcard docker-compose.yml)

run: ## Run the backend server, rebuilding and restarting on change
	mise exec -- gonext dev

build: ## Build all backend packages
	mise exec -- go build ./...

test: export MISE_ENV = test
test: ## Start the database container if any, migrate the test database (mise.test.toml), run all backend tests
	@$(if $(HAS_DB_CONTAINER),docker compose up -d --wait db &&) \
	$(MAKE) migrate && \
	mise exec -- go test -race ./...

vet: ## Run go vet on the backend
	mise exec -- go vet ./...

openapi: ## Regenerate docs/openapi.yaml and the typed frontend client
	mise exec -- gonext openapi

openapi-check: ## Fail if docs/openapi.yaml is stale (fix with `make openapi`)
	mise exec -- gonext openapi --check

lint: ## Run golangci-lint on the backend
	mise exec -- golangci-lint run ./...

vulncheck: ## Run govulncheck on the backend
	mise exec -- go tool govulncheck ./...

secrets-scan: ## Scan the full repo (working tree + history) for leaked secrets
	mise exec -- gitleaks detect --redact -v

tidy: ## Tidy go.mod and go.sum
	mise exec -- go mod tidy

db-up: ## Start the local database container (a SQLite project has none)
ifneq ($(HAS_DB_CONTAINER),)
	docker compose up -d --wait
else
	@echo "SQLite needs no database container"
endif

db-down: ## Stop the local database container (a SQLite project has none)
ifneq ($(HAS_DB_CONTAINER),)
	docker compose down
else
	@echo "SQLite needs no database container"
endif

migrate: ## Apply pending migrations to the local database
	mise exec -- gonext migrate

makemigrations: ## Write each domain's next migration from its Bun models
	mise exec -- gonext makemigrations

smoke: ## Migrate the local database, build/run the server, run the Bruno collection against it, then stop the server
	@$(if $(HAS_DB_CONTAINER),docker compose up -d --wait db &&) \
	$(MAKE) migrate && \
	mise exec -- go build -o /tmp/backend-smoke-server ./backend || exit 1; \
	mise exec -- sh -c '\
		lsof -ti tcp:$$PORT | xargs -r kill 2>/dev/null; \
		/tmp/backend-smoke-server & \
		SERVER_PID=$$!; \
		trap "kill $$SERVER_PID 2>/dev/null; rm -f /tmp/backend-smoke-server" EXIT; \
		sleep 1; \
		cd docs/bruno && bru run . --env Local -r'

frontend-dev: ## Run the frontend dev server
	mise exec -- pnpm --dir frontend dev

frontend-build: ## Build the frontend for production
	mise exec -- pnpm --dir frontend build

frontend-test: ## Run frontend tests
	mise exec -- pnpm --dir frontend test

frontend-lint: ## Lint the frontend with Biome
	mise exec -- pnpm --dir frontend lint

frontend-typecheck: ## Type-check the frontend with tsc
	mise exec -- pnpm --dir frontend typecheck

frontend-audit: ## Audit frontend production dependencies for vulnerabilities
	mise exec -- pnpm --dir frontend audit --prod

hooks-install: ## Install the lefthook git hooks for this repo
	mise exec -- lefthook install

doctor: ## Check that this project's setup still matches its guardrails
	mise exec -- gonext doctor
