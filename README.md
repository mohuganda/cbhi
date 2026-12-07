# CBHF

Community-Based Health Financing application with a Go API, TypeScript/React frontend, and PostgreSQL database.

See [the development, production, and release guide](docs/OPERATIONS.md) for the
complete workflow. Run `make help` for development, database, validation,
production deployment, and release commands.
See [the SSH deployment pipeline guide](docs/DEPLOYMENT.md) to configure automatic
production deployment after every merge to `main`.

## Start development

1. Run `make init` to create `.env`, then edit the development database credentials.
2. Start all services:

   ```sh
   docker compose up --build
   ```

3. Open the frontend at <http://localhost:3000>.

The API is available at <http://localhost:8080>, and its database-aware health endpoint is <http://localhost:8080/health>.

## Useful commands

```sh
docker compose ps
docker compose logs -f backend frontend
docker compose down
```

Development connects to an existing PostgreSQL database on `host.docker.internal:5433`.
The application does not initialize the database or run migrations automatically.
Apply schema migrations with `make migrate-up`; see [Database migrations](#database-migrations).
The application Compose file does not manage the database. For a separate optional
development database, run `make db-up`, then `make dev DEV_DATABASE=local`; it uses
the `compose.database.yaml` overlay and a
persistent development-only volume. It still requires the maintainer-supplied CBHF
schema before the application can use its tables.

## Data flow

The browser requests `/api/*` from the Vite development server. Vite proxies those calls to the Go container. The Go API is the only application service that connects to PostgreSQL.

## Production images and GitHub Container Registry

The `Production containers` GitHub Actions workflow tests Go (with the race detector),
runs dependency vulnerability scans, frontend tests and its production build, and smoke tests both containers against
an isolated PostgreSQL instance. Pull requests run checks only. The `Release`
workflow automatically prereleases pushes to `main`, supports manual prereleases,
and publishes final releases when a release PR is merged.
It calls the container workflow to publish these images after checks pass:

- `ghcr.io/mohuganda/cbhi-backend`
- `ghcr.io/mohuganda/cbhi-frontend`

Images support `linux/amd64` and `linux/arm64`, include source/revision labels,
SBOMs and build provenance, and use these tags:

- `sha-<full commit SHA>` for a specific build (recommended for deployment).
- `edge` for current prerelease builds and `latest` for the final release.
- The exact release tag, such as `v1.0.0`, for tagged releases.

Publishing uses the workflow's `GITHUB_TOKEN` with `packages: write`; no publishing
PAT secret is needed. Actions must be enabled in the repository. Package visibility
is controlled separately in GitHub; retain private visibility for private deployments.
For a fork, image names follow its repository owner and name automatically; change
`GHCR_REPOSITORY` to match when deploying.

## Prereleases and final release PRs

Ordinary pushes and PR merges into `main` publish numbered release candidates,
such as `v0.1.2-rc.1`, then `v0.1.2-rc.2`. GitHub marks these as prereleases.
Both candidate images receive the version tag, a commit SHA tag, and `edge`.
The `latest` image tag and GitHub's latest final release remain on the final version.
Existing final releases are preserved.

Manual workflow runs also produce prereleases. Select **Actions → Release → Run
workflow** on `main`, choose a patch/minor/major base or supply a base such as
`v1.0.0`; the workflow adds the next `-rc.N` suffix. From the CLI:

```sh
make release
make release BUMP=minor
make release VERSION=v1.0.0
```

When a candidate is ready, a maintainer opens a final release PR:

```sh
make release-pr                       # Next patch final version
make release-pr BUMP=minor            # Next minor final version
make release-pr VERSION=v0.1.2        # Explicit final version
```

This creates a `release/vX.Y.Z` branch in the selected repository and a PR that
changes the root `VERSION` file. Review the candidate and PR checks, then merge
that PR into `main`. The push workflow verifies its merged-PR metadata and version
change, validates the merge commit, publishes `vX.Y.Z` images with `latest`, and
creates the final GitHub release without a suffix. The final images are built
from the reviewed merge commit; this is a new build, not a retagging of the RC
image. Direct pushes to `VERSION` and ordinary PRs cannot trigger final releases.
Maintainers create and merge release PRs; the workflow does not open them automatically.

Versions increase relative to existing final releases. Candidate numbering is
independent for each base. Rerunning a completed workflow keeps its version and
images; the run ID in release notes allows failed runs to resume their original
draft. GitHub serializes release workflows with one running and one pending run.

Each final release and prerelease includes `compose.production.yaml`,
`production.env.example`, `README.md`, `OPERATIONS.md`, and `release.json` with the
source commit, prerelease flag, image names, and immutable digests. The environment
example contains that release's version and registry namespace.

The workflow uses `GITHUB_TOKEN` for publishing and reads merged PR metadata.
`make release-pr` uses the maintainer's authenticated GitHub CLI account and needs
repository write access. No publishing PAT secret or bot PR creation setting is
required. Human-pushed `v*` tags and standalone container runs publish images
without creating a GitHub release or updating the final `latest` alias.

## Deploy production

Every release from `main` (the candidate built for each merge, and final releases)
calls the SSH production deployment workflow after publication, applying pending
migrations first. Configure the GitHub `production` environment and server first,
following [DEPLOYMENT.md](docs/DEPLOYMENT.md). Redeploy an existing release with
`make deploy VERSION=vX.Y.Z` (or `vX.Y.Z-rc.N`). The local-host instructions below are
for manual Compose deployments; use the pipeline once a server is pipeline-managed.

1. Start the bundled PostgreSQL service and import the existing CBHF schema,
   following [PRODUCTION_DATABASE.md](docs/PRODUCTION_DATABASE.md). **This repository does not include the initial schema or the
   migrations referenced by earlier releases.** Obtain and verify those SQL files
   from the database maintainer before deploying. In particular, service unit prices
   and soft deletion require the appropriate `unit_price` and `is_current` columns.
   Existing-schema integration tests require a disposable copy of that schema and
   are not exercised by the empty-database container smoke test.
2. Copy `.env.production.example` to `.env.production`. Set separate `POSTGRES_PASSWORD` and `CBHI_DATABASE_PASSWORD` values, a unique
   `JWT_SECRET` generated with `openssl rand -hex 32`, and a published `IMAGE_TAG`.
   Generate the database passwords with `openssl rand -hex 32` so they are URL-safe.
   Keep this file private and out of source control.
3. For private packages, log in on the deployment host using a GitHub personal access
   token (classic) with `read:packages` and access to these packages:

   ```sh
   read -r -s GHCR_TOKEN
   printf '%s' "$GHCR_TOKEN" | docker login ghcr.io -u YOUR_GITHUB_USERNAME --password-stdin
   unset GHCR_TOKEN
   ```

4. Pull and start the versioned images:

   ```sh
   docker compose --env-file .env.production -f compose.production.yaml pull backend frontend
   docker compose --env-file .env.production -f compose.production.yaml up -d --wait
   docker compose --env-file .env.production -f compose.production.yaml ps
   curl --fail http://127.0.0.1:3000/healthz
   ```

The frontend serves static files and proxies `/api/` to the backend.
Both containers run as non-root users with read-only filesystems, dropped capabilities,
health checks, restart policies, and bounded logs. The frontend is published on all
IPv4 interfaces at port 3000 by default; the backend is published at port 8081.
Point your HTTPS reverse proxy to the application server's port 3000, or route
`/api/` directly to port 8081. Preserve the `/api/` prefix when proxying to the
backend. Configure your production domain and certificate before serving users.
`/healthz` checks Nginx; backend `/health` checks its database connection.
PostgreSQL is published on all IPv4 interfaces at port 5432 by default
(`POSTGRES_PORT`). Connect clients to the server using the configured database
credentials and restrict this port to trusted client addresses in the host firewall.

Before a release, back up the database and verify a restore. To roll back application
images, set `IMAGE_TAG` to a previously published SHA or release tag and repeat pull
and up. Database changes need a separate compatibility and rollback plan.

To validate containers locally without using the application database:

```sh
docker build --target production -t cbhi-backend:smoke backend
docker build --target production -t cbhi-frontend:smoke frontend
bash scripts/smoke-containers.sh
```


## Group membership counts

Run `make migrate-up` (migration `20261020000000_group_membership_counts`) before using
the membership fields. Existing groups have unspecified counts until edited.
Total membership can be captured alone; male and female counts may both be blank.
When supplied, they must add up to total membership. These counts describe all
group members, including people not individually registered in CBHF.

## Administrative costs

Run `make migrate-up` (migration `20261020000001_administrative_costs`) before using the
Administrative costs page. Select a month and enter spending in UGX for the user's
primary active organisation. Each new entry is saved separately.
Records are visible within the authenticated user's accessible organisation hierarchy.
Amounts may be zero and have up to two decimal places; months must be current or past.

## Scheme financial capture

The Administrative costs form captures revenue,
administration costs with a cost type (Airtime, Transport, Mobilization or Other), and HR costs. Selecting Other requires a cost description.
Only the scheme key is resolved on the server from the account’s organisation
assignment and stored with the financial details; names and locations are mapped
from existing scheme and organisation records. The scheme and facility form
section is omitted, including the onboarding date input.
Revenue is optional. Select **Add revenue entry** to record revenue. New revenue entries support Grants, Subsidies and Donations. Existing Premiums
entries remain editable. Revenue entries support
Financial or In kind; GoU, USG or a named Other entity. In-kind entries
require a description and an estimated UGX value. Entity name is shown only for
Other sources; contribution description is shown only for In kind categories.

Apply `backend/migrations/20261112_scheme_financial_capture.sql` after the original
administrative-cost migration before running this version. Existing rows are
preserved as legacy records. Also apply
`backend/migrations/20261117_multiple_administrative_costs.sql` before running this
version. Records are scoped to the user's organisation. Multiple entries, including
entries of the same cost type, can be saved in one month. Use **Add cost entry**
to add multiple costs within a record, each with a type followed by its amount.
The server calculates the administration total from those entries; editing updates only the
selected record. The database captures the current date automatically as the period
date for new entries and preserves it when editing. Utilisation costs are no longer captured or exported.
The assigned organisation must have exactly one current scheme; ambiguous or
missing assignments produce an error. Saving does not require facility level,
location names or onboarding dates.
Editing requires an active direct assignment to the record's organisation.

Use **Add costs** above the Saved financial records table to open the financial
entry popup. Each row provides **Edit** and **Delete** actions. Saving refreshes
the row and closes the popup; deleting requires confirmation and is restricted
to the authenticated user's accessible organisations.

## Database migrations

Schema changes live in `backend/migrations` as
[golang-migrate](https://github.com/golang-migrate/migrate) pairs named
`<YYYYMMDDHHMMSS>_<name>.up.sql` and `<YYYYMMDDHHMMSS>_<name>.down.sql`. They
are embedded in the API binary and applied with its `migrate` command, so the
production image needs no extra tool. The applied version is recorded in the
`schema_migrations` table, and a PostgreSQL advisory lock stops two runs from
applying migrations at the same time. Migrations never run when the API starts.

```sh
make migrate-create NAME=add_member_email   # new empty up/down pair
make migrate-up                             # apply pending migrations (development)
make migrate-up STEPS=1                     # apply only the next one
make migrate-down STEPS=1                   # roll back the last one
make migrate-goto MIGRATION_VERSION=20261020000000
make migrate-version
make prod-db-backup BACKUP_FILE=backups/before-migration.dump
make prod-migrate                           # apply pending migrations (production)
make prod-migrate-version
```

The development targets run inside the backend development container against the
database in `DATABASE_URL`. The API binary takes the same commands directly:
`api migrate up|up N|down N|goto V|version|force V`.

Writing migrations:

- Each file runs in a single transaction, so a failing migration leaves no partial
  changes. Do not add `BEGIN`/`COMMIT`. Statements that cannot run in a
  transaction, such as `CREATE INDEX CONCURRENTLY`, need their own migration.
- Write a `.down.sql` that reverses the `.up.sql` completely. Rolling back a
  migration that creates a table deletes that table's data, so back up first.
- Never edit a migration that has been merged. Add a new one instead.

If a migration fails, its version is marked dirty and further runs stop. Check
what was applied, fix the schema by hand, then run
`make migrate-force MIGRATION_VERSION=<version>` with the failed version if its
changes are now fully in place, or with the previous version if they are not.

Existing databases: the two migrations from before golang-migrate
(`20261020000000_group_membership_counts` and `20261020000001_administrative_costs`)
check for their changes first. On a database where they were applied by hand, or
one loaded from `db/cbhi.sql`, `migrate up` records them without changing anything,
so no manual baseline step is needed.

## Idempotent requests

Apply `backend/migrations/20261125_idempotency_keys.sql` once before running this
version. Authenticated `POST`, `PUT`, `PATCH` and `DELETE` requests may send an
`Idempotency-Key` header (1 to 255 visible ASCII characters). The first request
with a key runs normally and its response is stored for 24 hours. A retry with the
same key and the same request returns the stored response with
`Idempotent-Replayed: true` instead of running again, so a member, enrollment or
payment is never recorded twice because a request was resent.

- Keys are scoped to the signed-in user. Requests without the header behave as before.
- Requests match by method, path, query string and body. JSON bodies match by
  content, so key order and whitespace do not matter.
- Reusing a key for a different request returns `422`.
- A retry sent while the first request is still running returns `409` with
  `Retry-After`. If the first request has not finished after one minute, it is
  presumed to have crashed and the retry runs instead.
- `5xx`, `401`, `403`, `408`, `425` and `429` responses, and handler panics,
  are not stored, so the request can be retried. Other responses, including
  validation errors, are replayed.
- If the key store is unavailable, the request is refused with `503` rather than
  run unprotected. Bodies over 1 MiB sent with a key are refused with `413`.
- Expired keys are removed hourly.

The web app sends a new key with every authenticated change and resends it with
the same key after a network failure, `502`, `503`, `504`, or a `409` that carries
`Retry-After`, up to three attempts.
