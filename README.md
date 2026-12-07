# CBHI

Community-Based Health Insurance application with a Go API, TypeScript/React frontend, and PostgreSQL database.

## Start development

1. Optionally copy `.env.example` to `.env` and change the development credentials.
2. Start all services:

   ```sh
   docker compose up --build
   ```

3. Open the frontend at <http://localhost:3000>.

The API is available at <http://localhost:8080>, and its database-aware health endpoint is <http://localhost:8080/health>.

## Useful commands

```sh
docker compose ps
docker compose logs -f backend frontend database
docker compose down
```

Development connects to an existing PostgreSQL database on `host.docker.internal:5433`.
The application does not initialize the database or run migrations automatically.
The database is not managed by this Compose project.

## Data flow

The browser requests `/api/*` from the Vite development server. Vite proxies those calls to the Go container. The Go API is the only application service that connects to PostgreSQL.

## Production images and GitHub Container Registry

The `Production containers` GitHub Actions workflow tests Go (with the race detector),
runs dependency vulnerability scans, frontend tests and its production build, and smoke tests both containers against
an isolated PostgreSQL instance. Pull requests run checks only. Pushes to `main`,
`v*` tags, and manual runs publish these images after checks pass:

- `ghcr.io/jabahum/cbhi-backend`
- `ghcr.io/jabahum/cbhi-frontend`

Images support `linux/amd64` and `linux/arm64`, include source/revision labels,
SBOMs and build provenance, and use these tags:

- `sha-<full commit SHA>` for a specific build (recommended for deployment).
- `latest` for the current default branch.
- The exact release tag, such as `v1.0.0`, for tagged releases.

Publishing uses the workflow's `GITHUB_TOKEN` with `packages: write`; no publishing
PAT secret is needed. Actions must be enabled in the repository. Package visibility
is controlled separately in GitHub; retain private visibility for private deployments.
For a fork, image names follow its repository owner and name automatically; change
`GHCR_REPOSITORY` to match when deploying.

## Deploy production

1. Provision a PostgreSQL database with the existing CBHI schema and application
   database user. **This repository does not include the initial schema or the
   migrations referenced by earlier releases.** Obtain and verify those SQL files
   from the database maintainer before deploying. In particular, service unit prices
   and soft deletion require the appropriate `unit_price` and `is_current` columns.
   Existing-schema integration tests require a disposable copy of that schema and
   are not exercised by the empty-database container smoke test.
2. Copy `.env.production.example` to `.env.production`. Set `DATABASE_URL`, a unique
   `JWT_SECRET` generated with `openssl rand -hex 32`, and a published `IMAGE_TAG`.
   URL-encode special characters in database credentials. Use verified database TLS
   for remote connections. Keep this file private and out of source control.
3. For private packages, log in on the deployment host using a GitHub personal access
   token (classic) with `read:packages` and access to these packages:

   ```sh
   read -r -s GHCR_TOKEN
   printf '%s' "$GHCR_TOKEN" | docker login ghcr.io -u YOUR_GITHUB_USERNAME --password-stdin
   unset GHCR_TOKEN
   ```

4. Pull and start the versioned images:

   ```sh
   docker compose --env-file .env.production -f compose.production.yaml pull
   docker compose --env-file .env.production -f compose.production.yaml up -d --wait
   docker compose --env-file .env.production -f compose.production.yaml ps
   curl --fail http://127.0.0.1:3000/healthz
   ```

The frontend serves static files and proxies `/api/` to the private backend.
Both containers run as non-root users with read-only filesystems, dropped capabilities,
health checks, restart policies, and bounded logs. Only the frontend is published,
on loopback port 3000 by default. Put your HTTPS reverse proxy on that host in front
of it and configure your production domain and certificate before serving users.
`/healthz` checks Nginx; backend `/health` checks its database connection.

Nginx sends a Content-Security-Policy that only runs the site's own scripts, so an
injected script cannot run and read the access token from browser storage. It allows
fonts from Google Fonts and Carbon's CDN (`1.www.s81c.com`). If you add a script,
stylesheet, font, image or API host from another origin, add it to the policy in
`frontend/nginx.conf` or the browser will block it. The Vite development server does
not send the policy.

Before a release, back up the database and verify a restore. To roll back application
images, set `IMAGE_TAG` to a previously published SHA or release tag and repeat pull
and up. Database changes need a separate compatibility and rollback plan.

To validate containers locally without using the application database:

```sh
docker build --target production -t cbhi-backend:smoke backend
docker build --target production -t cbhi-frontend:smoke frontend
bash scripts/smoke-containers.sh
```
