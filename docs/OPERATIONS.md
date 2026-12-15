# Development, production, and release guide

This guide follows the project from a fresh checkout to a verified production
deployment. Run commands at the repository root. Run `make help` to see every
target. `make` alone prints the same help and does not start services or releases.

## 1. Tools and repository access

For development, install Git, Docker with the Compose plugin, GNU Make, Python 3,
Node.js 22.12 or newer (prefer the Node 22 version used by the Dockerfile), npm,
and Go at the version required by `backend/go.mod` (currently at least 1.26.9).
The Go race detector also needs a C compiler on the native development machine.
Install GitHub CLI (`gh`) to manage PRs and releases.

```sh
git clone https://github.com/mohuganda/cbhi.git
cd cbhi
make doctor
gh auth login
gh auth status
```

If you work from your own fork, keep `origin` pointed at your fork and add the
official repository as `upstream`:

```sh
git remote add upstream https://github.com/mohuganda/cbhi.git
git remote -v
```

Skip `remote add` if `upstream` already exists. This checkout uses
`origin=https://github.com/jabahum/cbhi` and
`upstream=https://github.com/mohuganda/cbhi`. Make release commands default to
`REPO=mohuganda/cbhi`, regardless of the Git remote names.

## 2. Development configuration and database

```sh
make init
```

Edit `.env`. `make init` keeps an existing file and creates a new one with private
permissions. The development file contains `POSTGRES_USER`, `POSTGRES_PASSWORD`,
`POSTGRES_DB`, `JWT_SECRET`, `ACCESS_TOKEN_TTL`, `SESSION_MAX_AGE`, `NATIONALITIES`, `BACKEND_PORT`, and `FRONTEND_PORT`.
Keep real credentials in ignored env files, never in example files or commits.

Choose one database setup:

| Setup | Commands and connection |
| --- | --- |
| Existing development database | Default `make dev` connects to `host.docker.internal:5433` using `.env` credentials. Docker Desktop provides this host name; the Compose file adds its Linux host-gateway mapping. On Linux the database must accept connections from the Docker bridge, or use the local database option below. |
| Optional local development database | Run `make db-up`, install the schema, then `make dev DEV_DATABASE=local`. The Compose overlay points the backend directly at `database:5432` on the application network. PostgreSQL is also available on host loopback port 5433. |

If host port 5433 is already occupied, keep using that existing development
database instead of starting a second one. The optional database stores its data
in the `development_postgres_data` named volume. Its development credentials are
initialized on the first startup; changing `.env` later does not change database
roles or passwords inside an existing volume.

**The initial CBHF schema and historical migration SQL are absent from this
repository. Obtain the reviewed schema, migrations, required reference data,
and initial administrator setup from the database maintainer. An empty PostgreSQL
database passes the connection health check but cannot serve application data.**

For the optional development database, apply a reviewed SQL file with:

```sh
make db-import SQL_FILE=/absolute/path/to/cbhi-schema.sql
make migrate-up
make db-shell
make db-status
```

`db-import` stops at a SQL error, but statements already applied by a SQL file
without a transaction can remain applied. Use the maintainer's transaction and
retry instructions. These targets use the development Compose project and do
not use `.env.production`. Do not load production patient or member data into an
unapproved development environment.

## 3. Run and change the application

With an existing database:

```sh
make dev
```

With the optional local database:

```sh
make dev DEV_DATABASE=local
```

Open <http://localhost:3000>. The API listens at <http://localhost:8080> and
<http://localhost:8080/health> checks database connectivity. Vite proxies browser
requests under `/api/` to the backend container.

```sh
make dev-status
make dev-logs
make dev-logs SERVICE=backend
make dev-config
```

For the local database setup, add `DEV_DATABASE=local` to development targets
when you want them to use that overlay. React changes use Vite's live reload.
The Go development container runs `go run`; restart it after backend code changes:

```sh
docker compose --env-file .env -f compose.yaml restart backend
# For the optional database setup:
docker compose --env-file .env -f compose.yaml -f compose.database.yaml restart backend
```

Rebuild with `make dev` when Dockerfiles or dependencies change. Stop services
with `make dev-down`. `make dev-down DEV_DATABASE=local` stops the application
and optional database; named volumes remain. `make db-down` stops only the
optional database. No Make target deletes database volumes.

To save a development database backup before applying SQL changes:

```sh
make db-backup BACKUP_FILE=backups/before-migration.dump
```

This target covers only the optional local database. It creates a custom-format
PostgreSQL dump and refuses an existing destination. The `backups/` directory is
ignored by Git. Restore rehearsals should use a separate disposable database,
with `pg_restore` and the maintainer's instructions; do not restore over a running
application database by accident.

## 4. Validate changes before review

For native validation using the local Go and Node tools:

```sh
make check
```

This downloads locked dependencies, runs Go race tests, frontend tests and release
version tests, runs `go vet`, scans Go and npm dependencies, builds the API under
`backend/bin/`, and builds frontend assets under `frontend/dist/`.

Individual targets are available when iterating:

```sh
make install
make test
make backend-test
make frontend-test
make release-test
make vet
make audit
make build
```

For the production container path:

```sh
make container-check
# Or, after building the images already:
make smoke
```

The smoke test creates an isolated temporary PostgreSQL instance, runs the API and
frontend as non-root users with read-only filesystems, checks database connectivity,
checks frontend routes, and verifies that an authenticated API endpoint returns
401 through Nginx. It cleans up its own test containers and network. It does not
connect to the application's configured database or test the missing CBHF schema.
Tests guarded by `CBHI_INTEGRATION_TESTS` or
`CBHI_SOFT_DELETE_TEST_DATABASE_URL` need the relevant isolated database fixtures;
the default unit and smoke tests do not establish production-schema compatibility.

The repository currently tracks some generated frontend files, including test
output and TypeScript build metadata. After native tests/builds, review `git status`
and avoid committing generated changes that are unrelated to your work.

## 5. Review and merge upstream

Create a feature branch from the latest official `main`:

```sh
git fetch upstream main
git switch -c feature/describe-your-change upstream/main
# Implement the change, then run make check and make container-check.
git diff --check
git status --short
git add path/to/changed/files
git commit -m "Describe the concrete change"
git push -u origin feature/describe-your-change
gh pr create --repo mohuganda/cbhi --base main --head YOUR_FORK_OWNER:feature/describe-your-change
```

If you cloned the official repository directly and do not have `upstream`, use
`origin/main` and push the feature branch there; use its branch name as `--head`.
Wait for the PR's `Production containers` checks and review before merging.
Authorized maintainers can push directly to upstream `main`, but that push
immediately starts an automatic prerelease. Do not push incomplete release work to
`main` just to test a branch.

## 6. Automatic prereleases

Every ordinary push or PR merge into official `main` starts
`.github/workflows/release.yml` and publishes a release candidate, for example
`v0.1.2-rc.1`, followed by `v0.1.2-rc.2` for the next commit. The base defaults to
the next patch version after the highest reserved final version; RC numbers are
counted separately for each base. The first base in a new repository is `v0.1.0`.
Drafts reserve versions, so failed attempts can leave numbering gaps.

The pipeline reserves a draft, validates the triggering commit with tests, static
analysis, vulnerability scans, builds, and smoke tests, publishes both architectures,
attaches deployment assets, publishes the GitHub prerelease and deploys it to
production (see [DEPLOYMENT.md](DEPLOYMENT.md)). Prereleases do not replace
GitHub's latest final release. Final releases already published under
the former policy remain unchanged.

The images are `ghcr.io/mohuganda/cbhi-backend` and
`ghcr.io/mohuganda/cbhi-frontend`. Candidate builds receive `vX.Y.Z-rc.N`,
`sha-<full commit SHA>`, and `edge`. The `latest` image alias is updated only by a
final release from a merged release PR. Production runs the latest candidate from
`main`; final versions mark reviewed milestones. `release.json` records the commit, prerelease flag,
and immutable image digests.

```sh
make release-status
make release-watch RUN_ID=YOUR_RUN_ID
make release-show VERSION=v0.1.2-rc.1
make release-download VERSION=v0.1.2-rc.1
```

Downloaded assets go into the ignored `release-assets/` directory. They include
Compose configuration, a version-specific production env example, README,
operations guide, and `release.json`. GitHub also provides source archives.
Without `VERSION`, release-show/download select GitHub's latest final release,
not the most recent candidate. Download into a fresh directory when changing
versions, since GitHub CLI refuses to overwrite existing files by default.

## 7. Manual prereleases, final release PRs, and retries

Manual workflow runs also create prereleases:

```sh
make release                       # Next RC for the patch base
make release BUMP=minor            # Next RC for a minor base
make release BUMP=major            # Next RC for a major base
make release VERSION=v1.0.0        # Produces v1.0.0-rc.N, not a final release
```

Alternatively select **Actions → Release → Run workflow** on `main`. `VERSION`
is a stable base; do not include the `-rc.N` suffix when dispatching a candidate.
Only `main` is supported. To target a fork, set `REPO=owner/repository`.

When the candidate is ready, a maintainer opens a final release PR:

```sh
make release-pr VERSION=v0.1.2
# Or let the helper select the next patch/minor/major final version:
make release-pr
make release-pr BUMP=minor
```

The helper uses your `gh auth login` account and repository write access. It creates
`release/vX.Y.Z` from the selected repository's current `main`, commits the new
version to root `VERSION`, and opens the PR. Rerunning it for the same version
returns the existing open PR. It does not switch your local Git branch or merge
anything. It creates the PR in `REPO=mohuganda/cbhi` by default.

Review the candidate behavior, the `VERSION` change, and the PR's CI results, then
merge the release PR into `main`. The push workflow checks that the triggering
commit is the merge commit of a merged PR whose branch is `release/vX.Y.Z`, whose
base is `main`, and whose diff changes `VERSION` to the matching stable version.
Only that path creates the final `vX.Y.Z` GitHub release, removes the prerelease
flag, and updates both image `latest` aliases. Ordinary feature PRs and direct
version-file pushes remain prereleases. The final images are rebuilt and validated
from the reviewed merge commit rather than copied from a previous RC digest.

Final versions must increase monotonically, and existing tags cannot be moved to
another commit. Candidate numbers reset for a new base: after final `v0.1.2`, the
next ordinary push defaults to `v0.1.3-rc.1`. Maintainers open and merge release
PRs; there is no automatic PR creation or auto-merge. Keep a release PR version
current if another final release merges first.

Find the run with `make release-status`. For failures:

```sh
gh run view YOUR_RUN_ID --repo mohuganda/cbhi --log-failed
make release-retry RUN_ID=YOUR_RUN_ID
```

Retry the original run to keep its reserved version. A completed run is not
rebuilt. A new manual dispatch is a new candidate run and selects the next RC
number. The run ID in release notes connects retries to their draft or completed
release. If a final release fails, fix the cause and retry its original run when
possible. A later ordinary code-fix push produces a candidate; do not bypass the
release PR policy with a manual final tag.

GitHub serializes release workflows with one running and one pending run; rapid
pushes can replace an older pending run. Human-pushed `v*` tags and standalone
`Production containers` runs can publish images without creating a GitHub release
or moving the final `latest` image alias. Publishing uses `GITHUB_TOKEN`, with
read access to merged PR metadata. Release PR creation uses the maintainer's CLI
account, so no bot PR creation setting or additional publishing secret is needed.

## 8. Prepare the production host

For automatic SSH deployment after every merge to `main`, follow
[DEPLOYMENT.md](DEPLOYMENT.md). It documents server setup, GitHub environment
variables and secrets, digest-pinned deployments, health checks, and recovery.
The steps below describe running Compose directly on a host before adopting the
pipeline. Once pipeline-managed, use `make deploy VERSION=...` for redeployment
and rollback to keep its deployment history consistent.

Install Docker with Compose on the production host. If using this checkout's Make
targets, also install Make; production targets do not require Go or Node.
Provision the existing CBHF database schema, required migrations, reference data,
and initial account. Back up the database and verify a restore before changes.
Production Compose creates a PostgreSQL instance with a non-superuser
application role. Follow [PRODUCTION_DATABASE.md](PRODUCTION_DATABASE.md) for first
startup, schema import, backups, and database maintenance. Apply schema migrations
with `make prod-migrate` after a backup; they never run when the API starts.

```sh
make prod-init
```

Edit `.env.production` with:

| Variable | Value |
| --- | --- |
| `GHCR_REPOSITORY` | `mohuganda/cbhi` for the official release. |
| `IMAGE_TAG` | A published version such as `v0.1.0` or `sha-<full commit SHA>`, identical for both services. |
| `POSTGRES_DB` | Application database name; default `cbhi`. |
| `POSTGRES_PORT` | PostgreSQL port published on all IPv4 interfaces; default is `5432`. |
| `POSTGRES_PASSWORD` | PostgreSQL administrator password; generate a random hex value. |
| `CBHI_DATABASE_PASSWORD` | Different random hex password for the non-superuser API role `cbhi`. |
| `JWT_SECRET` | A unique random secret of at least 32 characters. Generate with `openssl rand -hex 32`. |
| `ACCESS_TOKEN_TTL` | Positive duration; default is `15m`. This is the idle timeout: the frontend renews the token through `POST /api/v1/auth/refresh` while the user is active, so users are signed out only after this long without activity. |
| `SESSION_MAX_AGE` | Duration no shorter than `ACCESS_TOKEN_TTL`; default is `12h`. Each sign-in is a session in `user_session`; after this long the user must sign in again, however active they are. A user has one session at a time: signing in while another device is in use asks first, then signs that device out. A device idle longer than `ACCESS_TOKEN_TTL` does not block. |
| `NATIONALITIES` | Optional comma-separated member Nationality options; default is the East African Community states (`UGANDA,KENYA,TANZANIA,RWANDA,BURUNDI,SOUTH SUDAN,DEMOCRATIC REPUBLIC OF THE CONGO,SOMALIA`). Names are upper-cased; the API refuses to start if the list is empty, has blank or duplicate entries, uses characters other than letters, spaces, `.`, `'` or `-`, or omits `UGANDA`. Restart the backend after changing it. |
| `FRONTEND_PORT` | HTTP port published on all IPv4 interfaces; default is `3000`. |
| `RATE_LIMIT_ENABLED` | Optional; default `true`. Set `false` to disable all API rate limiting. |
| `RATE_LIMIT_TRUSTED_PROXIES` | Comma-separated IPs or CIDR prefixes whose `X-Real-IP` header identifies the client. Production Compose defaults to Docker's private ranges (`172.16.0.0/12,192.168.0.0/16,10.0.0.0/8`) so the bundled nginx can forward browser addresses. If you place another reverse proxy or load balancer in front of nginx, configure nginx's `real_ip` module so `X-Real-IP` carries the true client address. |
| `RATE_LIMIT_IP_RATE` / `RATE_LIMIT_IP_BURST` | Every API request per client IP, except `/health`. Default `30/s`, burst `120`. Raise these for facilities where many users share one public IP. |
| `RATE_LIMIT_USER_RATE` / `RATE_LIMIT_USER_BURST` | Authenticated requests per user, checked before the account lookup. Default `15/s`, burst `60`. |
| `RATE_LIMIT_LOGIN_IP_RATE` / `RATE_LIMIT_LOGIN_IP_BURST` | `POST /api/v1/auth/login` attempts per client IP. Default `120/h`, burst `30`. |
| `RATE_LIMIT_LOGIN_ACCOUNT_RATE` / `RATE_LIMIT_LOGIN_ACCOUNT_BURST` | Failed logins per account (username or email, case-insensitive) from any IP. Successful logins are not charged. Default `10/h`, burst `5`: five quick failures, then one attempt every six minutes. |

Replace every `REPLACE_...` placeholder, protect the file (`chmod 600
.env.production`), and keep it out of source control. `prod-config` checks Compose
syntax and required substitutions; it does not prove that credentials, secrets,
the database schema, or TLS certificates are correct.

For private images, log into GHCR with a classic GitHub PAT that has
`read:packages` and access to these packages (authorize organization SSO where
required):

```sh
make prod-login
```

Provide your GitHub username and use the PAT as the password when prompted. Do not
paste tokens into a Make command or a committed env example. Configure your
production domain and an HTTPS reverse proxy that forwards to the application
server's port 3000 (`http://127.0.0.1:3000` if on the same host). The frontend
accepts traffic on all IPv4 interfaces and forwards `/api/` requests to the API.
The API is also published on all IPv4 interfaces at host port 8081, mapped to
container port 8080. A separate `/api/` proxy location can target port 8081;
use `proxy_pass http://APPLICATION_SERVER:8081;` without a trailing slash to
preserve the API path. Host port 8080 remains available for existing services.
PostgreSQL is published on the server's `POSTGRES_PORT` (default `5432`). Connect
with the configured database credentials and restrict this port to trusted client
addresses in the host firewall.
Configure the proxy's certificates and
operational monitoring before serving users.

## 9. Deploy and verify production

Run these targets **on the intended deployment host**:

```sh
make prod-config
make prod-deploy
make prod-status
make prod-logs SERVICE=backend
```

`prod-deploy` validates Compose, pulls the selected version, starts containers,
waits for healthy services, and checks API database connectivity and Nginx health.
It does not perform a rolling deployment or automatically roll back a failed
startup. Plan a maintenance window if replacement downtime matters.

Verify the configured public HTTPS endpoint, login, permissions, and key workflows
using approved test accounts and data. For default local port 3000:

```sh
curl --fail http://127.0.0.1:3000/healthz
curl --fail https://YOUR_PRODUCTION_DOMAIN/healthz
```

Nginx `/healthz` is a frontend health check; the backend `/health` also queries the
database connection. The Make health checks do not validate all tables or complete
business workflows. Keep application logs, error monitoring, database monitoring,
and backup/restore rehearsals in the deployment process.

If you are deploying from downloaded release assets without the checkout:

```sh
cp production.env.example .env.production
chmod 600 .env.production
# Edit .env.production with both database passwords and a unique JWT secret first.
docker login ghcr.io
docker compose --env-file .env.production -f compose.production.yaml config --quiet
docker compose --env-file .env.production -f compose.production.yaml pull backend frontend
docker compose --env-file .env.production -f compose.production.yaml up -d --wait
docker compose --env-file .env.production -f compose.production.yaml ps
```

## 10. Upgrade, rollback, and stop

Before upgrading, back up and rehearse restoring the production database through
the database provider or maintainer's tools. Review any new migrations in
`backend/migrations` and their compatibility with the current and new application
versions. After setting the new `IMAGE_TAG`, run `make prod-migrate` (it uses the
new image, which contains the migrations) and check the result with
`make prod-migrate-version`. `make db-import` is exclusively for the optional
development database.

Set `IMAGE_TAG` in `.env.production` to the new published version, then run
`make prod-deploy` and verify the public workflows. To roll back the application,
set `IMAGE_TAG` to the previous known-good version and run `make prod-deploy`
again. A container rollback does not reverse database migrations or restore data.
Use the agreed migration rollback/restore plan if database compatibility changed.

`make prod-down` stops the production application and bundled database while
preserving its persistent volume. The development, optional database, and production
commands use separate Compose file selections and env files; check them before
running operational commands on a host with several environments.

## Passwords

Users sign in with a username or email and a password. Only bcrypt hashes are
stored, and the audit log strips them.

### New users

An administrator sets a temporary password when creating a user. The account is
created with `must_change_password` set, so at the first sign-in the user sees only
a "Change your password" screen:

- every API route except `GET /auth/me`, `POST /auth/refresh`, `POST /auth/password`
  and `POST /auth/logout` answers `403 {"code":"password_change_required"}`;
- choosing their own password clears the flag and opens the app with the same
  session; "Log out" ends the session instead.

### Changing your own password

Signed-in users change their password from the account menu (`POST /auth/password`
with the current and new password). Their other sessions end.

### Resetting a user's password (administrators)

There is no emailed reset link yet. A Scheme Administrator resets the password and
gives the user a temporary one in person or by phone:

1. **Users** → select the user → **Edit user** → **Reset password**, then confirm.
2. The form shows a generated temporary password once, such as `k7Qm-xR4p-9tWz`,
   with a copy button. It is not stored anywhere in readable form and cannot be
   shown again; if it is lost, reset again.
3. Give it to the user. When they sign in with it they must choose their own
   password before they can do anything else, as for a new user.

The reset also:

- ends the user's sessions on every device. Those devices return to sign-in with
  "An administrator reset your password. Sign in with the temporary password they
  gave you.";
- stops the old password working at once;
- is recorded in the audit log as an update of the user by the administrator, with
  `must_change_password` set to true. The password is not logged.

Rules:

| Case | Result |
|---|---|
| User is in one of the administrator's units (or below) | Reset |
| User is outside the administrator's units, or does not exist | `404 user not found` |
| The administrator's own account | `400`: use the account menu instead |
| Inactive or deactivated account | `400`: activate it first, so a reset can't quietly reopen it |
| Caller is not a Scheme Administrator | `403` |

Temporary passwords are 12 random characters in three groups of four from an
alphabet without look-alikes (no `0/O`, `1/l/I`), about 70 bits. They meet the
8-character minimum for passwords but are meant for one sign-in only.

API: `POST /api/v1/users/{uuid}/password-reset`, no body. It returns
`200 {"temporary_password": "...", "sessions_ended": 1}` with
`Cache-Control: no-store`.

If no administrator can sign in, reset one in SQL and have them change it at
sign-in. Generate the hash with bcrypt (cost 10 or more) outside the database:

```sql
UPDATE "user" SET password_hash = '<bcrypt hash>', must_change_password = TRUE
WHERE username = 'someone';
UPDATE user_session SET revoked_at = CURRENT_TIMESTAMP, revoke_reason = 'password_reset'
WHERE user_id = (SELECT id FROM "user" WHERE username = 'someone') AND revoked_at IS NULL;
```

## Audit log

Database triggers record every change in the append-only `access_audit_log`,
whether it came from the API, a seed script or manual SQL:

- **Access:** role assignments (`user_role`), organisation unit assignments
  (`user_organization`) and role privileges (`role_privilege`).
- **Data:** members, enrolments (`policy_member`), invoices, payments, encounters,
  services used, groups, group memberships, users, schemes, packages (`policy`),
  organisations and roles.

Each row holds the operation, the record, when it happened, who made it, the
organisation unit the record belongs to, and the row before and after as JSON.

- `actor` is the signed-in username when the API set one. Otherwise it is the
  row's `assigned_by`, `updated_by` or `created_by`, else the database login as
  `db:<role>`.
- The unit is the record's own `organisation_unit_id`. Without one, it comes from
  the scheme (packages, enrolments, invoices, payments, and members through their
  current enrolment), the group (group memberships) or the provider (encounters
  and services used).
- Password hashes are never stored.
- The table is append-only: updates and deletes on it are refused.
- Rolling back `20261209100000_audit_log` deletes the history, so back up the
  table first.

The Audit Logs page (`GET /api/v1/audit-logs`, Scheme Administrators) lists
entries filed under the viewer's units, newest first, filtered by record type,
user, record ID and date. Entries with no unit, such as users and roles, are
shown only to viewers at the national unit.

To see a user's access history in SQL:

```sql
SELECT occurred_at, table_name, operation, actor, before, after
FROM access_audit_log
WHERE subject_user_id = (SELECT id FROM "user" WHERE username = 'someone')
ORDER BY occurred_at;
```

## Common overrides

```sh
make dev DEV_ENV=.env.team DEV_DATABASE=local
make prod-deploy PROD_ENV=.env.production.staging
make release-status REPO=YOUR_FORK_OWNER/cbhi
make release-pr BUMP=minor REPO=mohuganda/cbhi
```

The Makefile does not source env files into your shell. Docker Compose loads them
for the selected environment. Use the same env-file override consistently for
start, status, logs, and stop commands. Values passed to Make are local command
arguments; never use them to carry secrets.
