.DEFAULT_GOAL := help
SHELL := /bin/bash
.NOTPARALLEL:
.PHONY: prod-db-up prod-db-shell prod-db-import prod-db-backup prod-db-test

prod-db-test: ## Verify production PostgreSQL using a unique disposable test volume
	bash scripts/test-production-database.sh

DOCKER ?= docker
GO ?= go
NPM ?= npm
GH ?= gh
PYTHON ?= python3
DEV_ENV ?= .env
DEV_DATABASE ?= external
PROD_ENV ?= .env.production
REPO ?= mohuganda/cbhi
REF ?= main
BUMP ?= patch
VERSION ?=
RUN_ID ?=
SERVICE ?=
BACKUP_FILE ?= backups/development.dump
SQL_FILE ?=
NAME ?=
STEPS ?=
MIGRATION_VERSION ?=
MIGRATIONS_DIR = backend/migrations
DEV_COMPOSE = $(DOCKER) compose --env-file "$(DEV_ENV)" -f compose.yaml $(if $(filter local,$(DEV_DATABASE)),-f compose.database.yaml,)
DB_COMPOSE = $(DOCKER) compose --env-file "$(DEV_ENV)" -f compose.yaml -f compose.database.yaml
PROD_COMPOSE = $(DOCKER) compose --env-file "$(PROD_ENV)" -f compose.production.yaml
MIGRATE_DEV = $(DEV_COMPOSE) run --rm --no-TTY backend go run ./cmd/api migrate
MIGRATE_PROD = $(PROD_COMPOSE) run --rm --no-TTY backend api migrate

.PHONY: help doctor init install dev dev-down dev-logs dev-status dev-config db-up db-down db-status db-logs db-shell db-backup db-import db-simulate db-simulate-remove migrate-create migrate-up migrate-down migrate-goto migrate-version migrate-force prod-migrate prod-migrate-version test backend-test frontend-test release-test deploy-test deploy-smoke vet audit build check images smoke container-check prod-init prod-config prod-login prod-pull prod-up prod-deploy prod-down prod-status prod-logs prod-check release release-pr release-status release-watch release-retry release-show release-download deploy deploy-status deploy-watch

help: ## Show available commands and configurable variables
	@awk 'BEGIN {FS = ":.*## "; print "CBHF commands:"} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-20s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@printf '\nVariables: DEV_ENV DEV_DATABASE PROD_ENV REPO REF BUMP VERSION RUN_ID SERVICE BACKUP_FILE SQL_FILE NAME STEPS MIGRATION_VERSION\nSee docs/OPERATIONS.md for the complete workflow.\n'

doctor: ## Check local development tools
	@command -v $(DOCKER) >/dev/null && $(DOCKER) compose version
	@$(DOCKER) info --format 'Docker server: {{.ServerVersion}}'
	@cd backend && $(GO) version
	@$(NPM) --version
	@node -e 'const [major,minor]=process.versions.node.split(".").map(Number); if(major<22||(major===22&&minor<12)) {console.error("Use Node 22.12+ (Node 22 LTS recommended)");process.exit(1)} console.log("Node: "+process.version)'
	@$(PYTHON) --version
	@$(GH) --version

init: ## Create the development env file without overwriting an existing file
	@if [ ! -e "$(DEV_ENV)" ]; then umask 077; cp .env.example "$(DEV_ENV)"; printf 'Created %s; edit database credentials before starting.\n' "$(DEV_ENV)"; else printf 'Keeping existing %s\n' "$(DEV_ENV)"; fi

install: ## Download locked native Go and frontend dependencies
	cd backend && $(GO) mod download
	cd frontend && $(NPM) ci --no-audit --no-fund

dev: ## Build and start development services in the background
	$(DEV_COMPOSE) up -d --build --wait

dev-down: ## Stop development services and preserve named volumes
	$(DEV_COMPOSE) down

dev-logs: ## Follow development logs (optionally SERVICE=backend or frontend)
	$(DEV_COMPOSE) logs --tail=100 -f $(SERVICE)

dev-status: ## Show development service health and ports
	$(DEV_COMPOSE) ps

dev-config: ## Validate development Compose without printing credentials
	$(DEV_COMPOSE) config --quiet

db-up: ## Start the optional isolated development PostgreSQL on port 5433
	$(DB_COMPOSE) up -d --wait database

db-down: ## Stop the optional development database and retain its container and data
	$(DB_COMPOSE) stop database

db-status: ## Show the optional development database status
	$(DB_COMPOSE) ps database

db-logs: ## Follow optional development database logs
	$(DB_COMPOSE) logs --tail=100 -f database

db-shell: ## Open psql in the optional development database
	$(DB_COMPOSE) exec database sh -c 'exec psql -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"'

db-backup: ## Back up the optional development database (never overwrite a file)
	@test ! -e "$(BACKUP_FILE)" || { echo 'Backup file already exists; choose another BACKUP_FILE.'; exit 1; }
	@mkdir -p "$$(dirname "$(BACKUP_FILE)")"
	@$(DB_COMPOSE) exec -T database sh -c 'exec pg_dump -U "$$POSTGRES_USER" -d "$$POSTGRES_DB" -Fc' > "$(BACKUP_FILE).partial" && mv "$(BACKUP_FILE).partial" "$(BACKUP_FILE)"
	@printf 'Saved development backup to %s\n' "$(BACKUP_FILE)"

db-import: ## Apply a maintainer-supplied SQL file to the optional DEVELOPMENT database
	@test -n "$(SQL_FILE)" && test -f "$(SQL_FILE)" || { echo 'Set SQL_FILE to a reviewed schema or migration SQL file.'; exit 1; }
	$(DB_COMPOSE) exec -T database sh -c 'exec psql -v ON_ERROR_STOP=1 -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"' < "$(SQL_FILE)"

db-simulate: ## Load four years of simulated activity into the optional DEVELOPMENT database (replaces any earlier simulation)
	$(DB_COMPOSE) exec -T database sh -c 'exec psql -q -v ON_ERROR_STOP=1 -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"' < scripts/simulate.sql

db-simulate-remove: ## Remove the simulated activity from the optional DEVELOPMENT database
	$(DB_COMPOSE) exec -T database sh -c 'exec psql -q -v ON_ERROR_STOP=1 -v remove_only=1 -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"' < scripts/simulate.sql

migrate-create: ## Create an empty up/down migration pair: NAME=lower_snake_case_description
	@[[ "$(NAME)" =~ ^[a-z0-9_]+$$ ]] || { echo 'Set NAME to a lower_snake_case description, e.g. NAME=add_member_email'; exit 1; }
	@version=$$(date -u +%Y%m%d%H%M%S); \
	if compgen -G "$(MIGRATIONS_DIR)/$${version}_*.sql" >/dev/null; then echo "Migration version $$version already exists; run the command again."; exit 1; fi; \
	up="$(MIGRATIONS_DIR)/$${version}_$(NAME).up.sql"; down="$(MIGRATIONS_DIR)/$${version}_$(NAME).down.sql"; \
	printf -- '-- %s: describe the schema change. The file runs in one transaction.\n\n' "$(NAME)" > "$$up"; \
	printf -- '-- %s: reverse every change made by the matching .up.sql file.\n\n' "$(NAME)" > "$$down"; \
	printf 'Created %s\nCreated %s\n' "$$up" "$$down"

migrate-up: ## Apply pending migrations to the development database (optionally STEPS=N)
	$(MIGRATE_DEV) up $(STEPS)

migrate-down: ## Roll back the last STEPS=N migrations on the development database
	@[[ "$(STEPS)" =~ ^[1-9][0-9]*$$ ]] || { echo 'Set STEPS to the number of migrations to roll back, e.g. STEPS=1'; exit 1; }
	$(MIGRATE_DEV) down $(STEPS)

migrate-goto: ## Migrate the development database up or down to MIGRATION_VERSION=...
	@test -n "$(MIGRATION_VERSION)" || { echo 'Set MIGRATION_VERSION to a migration version.'; exit 1; }
	$(MIGRATE_DEV) goto $(MIGRATION_VERSION)

migrate-version: ## Show the development database migration version
	$(MIGRATE_DEV) version

migrate-force: ## After fixing a failed migration by hand, set MIGRATION_VERSION=... on development
	@test -n "$(MIGRATION_VERSION)" || { echo 'Set MIGRATION_VERSION to the version the schema now matches.'; exit 1; }
	$(MIGRATE_DEV) force $(MIGRATION_VERSION)

test: backend-test frontend-test release-test deploy-test ## Run all existing unit tests

backend-test: ## Run Go tests with the race detector
	cd backend && $(GO) test -race ./...

frontend-test: ## Run frontend layout, dashboard, and permission tests
	cd frontend && $(NPM) test

release-test: ## Test release version selection
	$(PYTHON) -m unittest discover -s scripts -p 'test_release_version.py'

deploy-test: ## Test final-release manifest validation
	$(PYTHON) -m unittest discover -s scripts -p 'test_deployment.py'

deploy-smoke: ## Verify Linux rollout and rollback behavior using isolated fixtures
	$(DOCKER) run --rm --entrypoint bash -v "$(CURDIR):/workspace:ro" postgres:17-alpine /workspace/scripts/test-deploy-production.sh

vet: ## Run backend static analysis
	cd backend && $(GO) vet ./...

audit: ## Scan backend and frontend dependencies for vulnerabilities
	cd backend && $(GO) run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...
	cd frontend && $(NPM) audit --audit-level=high

build: ## Compile the API and build frontend production assets
	@mkdir -p backend/bin
	cd backend && $(GO) build -trimpath -o bin/api ./cmd/api
	cd frontend && $(NPM) run build

check: install test vet audit build ## Run native validation before opening a PR

images: ## Build local production images used by the isolated smoke test
	$(DOCKER) build --target production -t cbhi-backend:smoke backend
	$(DOCKER) build --target production -t cbhi-frontend:smoke frontend

smoke: ## Smoke test prebuilt images with an isolated, disposable database
	bash scripts/smoke-containers.sh

container-check: images smoke ## Build and verify hardened production containers

prod-init: ## Create the production env template with private permissions; keep existing files
	@if [ ! -e "$(PROD_ENV)" ]; then umask 077; cp .env.production.example "$(PROD_ENV)"; printf 'Created %s; replace every placeholder before deploying.\n' "$(PROD_ENV)"; else printf 'Keeping existing %s\n' "$(PROD_ENV)"; fi

prod-config: ## Validate production Compose without printing secret values
	$(PROD_COMPOSE) config --quiet

prod-login: ## Log in to GHCR interactively (use a classic PAT with read:packages)
	$(DOCKER) login ghcr.io

prod-pull: prod-config ## Pull the version configured in the production env file
	$(PROD_COMPOSE) pull backend frontend

prod-db-up: prod-config ## Start the production database only, before importing its schema
	$(PROD_COMPOSE) up -d --wait database

prod-db-shell: ## Open psql as the non-superuser application role
	$(PROD_COMPOSE) exec database sh -c 'exec psql -U cbhi -d "$$POSTGRES_DB"'

prod-db-import: ## Import reviewed production SQL (SQL_FILE=...), without dropping data
	@test -n "$(SQL_FILE)" && test -f "$(SQL_FILE)" || { echo 'Set SQL_FILE to the reviewed production schema or migration.'; exit 1; }
	$(PROD_COMPOSE) exec -T database sh -c 'exec psql -v ON_ERROR_STOP=1 -U cbhi -d "$$POSTGRES_DB"' < "$(SQL_FILE)"

prod-migrate: prod-config ## Apply pending migrations to production (run prod-db-backup first)
	$(MIGRATE_PROD) up

prod-migrate-version: prod-config ## Show the production database migration version
	$(MIGRATE_PROD) version

prod-db-backup: ## Back up production PostgreSQL; choose a new BACKUP_FILE destination
	@test "$(BACKUP_FILE)" != backups/development.dump || { echo 'Set BACKUP_FILE to a production backup destination.'; exit 1; }
	@test ! -e "$(BACKUP_FILE)" || { echo 'Backup already exists.'; exit 1; }
	@mkdir -p "$$(dirname "$(BACKUP_FILE)")"
	@umask 077; $(PROD_COMPOSE) exec -T database sh -c 'exec pg_dump -U cbhi -d "$$POSTGRES_DB" -Fc' > "$(BACKUP_FILE).partial" && mv "$(BACKUP_FILE).partial" "$(BACKUP_FILE)"

prod-up: prod-config ## Start the configured production version and wait for health checks
	$(PROD_COMPOSE) up -d --wait --wait-timeout 120

prod-deploy: prod-pull prod-up prod-check ## Pull, start, and verify the configured production version

prod-down: ## Stop production services without deleting any data volumes
	$(PROD_COMPOSE) down

prod-status: ## Show production service health
	$(PROD_COMPOSE) ps

prod-logs: ## Follow production logs (optionally SERVICE=backend or frontend)
	$(PROD_COMPOSE) logs --tail=100 -f $(SERVICE)

prod-check: ## Check production database connectivity and frontend health inside containers
	$(PROD_COMPOSE) exec -T backend wget --quiet --tries=1 --timeout=5 -O- http://127.0.0.1:8080/health
	$(PROD_COMPOSE) exec -T frontend wget --quiet --tries=1 --timeout=5 -O- http://127.0.0.1:8080/healthz

release: ## Dispatch a manual prerelease: BUMP=patch|minor|major or VERSION=vX.Y.Z base
	@test "$(REF)" = main || { echo 'Release workflow only supports REF=main.'; exit 1; }
	$(GH) workflow run release.yml --repo "$(REPO)" --ref "$(REF)" -f bump="$(BUMP)" -f version="$(VERSION)"

release-pr: ## Open a maintainer-reviewed final release PR: BUMP=minor or VERSION=vX.Y.Z
	REPO="$(REPO)" BUMP="$(BUMP)" VERSION="$(VERSION)" bash scripts/create-release-pr.sh

release-status: ## List recent automatic and manual release runs
	$(GH) run list --repo "$(REPO)" --workflow release.yml --limit 10

release-watch: ## Wait for one selected run: RUN_ID=...
	@test -n "$(RUN_ID)" || { echo 'Set RUN_ID from make release-status.'; exit 1; }
	$(GH) run watch "$(RUN_ID)" --repo "$(REPO)" --interval 20 --exit-status

release-retry: ## Retry failed jobs in the original run, retaining its selected version
	@test -n "$(RUN_ID)" || { echo 'Set RUN_ID to the failed release run.'; exit 1; }
	$(GH) run rerun "$(RUN_ID)" --repo "$(REPO)" --failed

release-show: ## Show a published release: VERSION=vX.Y.Z (empty means latest)
	$(GH) release view $(if $(VERSION),"$(VERSION)",) --repo "$(REPO)"

release-download: ## Download deployment assets: VERSION=vX.Y.Z (empty means latest)
	$(GH) release download $(if $(VERSION),"$(VERSION)",) --repo "$(REPO)" --dir release-assets

deploy: ## Manually deploy or roll back to a published release from main: VERSION=vX.Y.Z or vX.Y.Z-rc.N
	@test -n "$(VERSION)" || { echo 'Set VERSION to a published release.'; exit 1; }
	$(GH) workflow run deploy.yml --repo "$(REPO)" --ref main -f release_tag="$(VERSION)"

deploy-status: ## List standalone deployment runs (automatic deployments appear under Release)
	$(GH) run list --repo "$(REPO)" --workflow deploy.yml --limit 10

deploy-watch: ## Watch any selected deployment or release run: RUN_ID=...
	@test -n "$(RUN_ID)" || { echo 'Set RUN_ID from deploy-status or release-status.'; exit 1; }
	$(GH) run watch "$(RUN_ID)" --repo "$(REPO)" --interval 20 --exit-status
