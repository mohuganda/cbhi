# Production PostgreSQL

Production Compose publishes PostgreSQL 17 on all IPv4 interfaces at host port
5432 by default. Set `POSTGRES_PORT` to choose another host port. Connect external
clients to the server using the configured database credentials and restrict the
port to trusted client addresses in the host firewall. The backend connects over
the internal database network. Data persists in the fixed Docker
volume `cbhi-production-postgres-data`, independently of release directories.
Stopping Compose preserves this volume; do not use `down --volumes` in production.

The administrator is `postgres`. The API uses `cbhi`, a database owner without
superuser, role-creation, replication, or database-creation privileges.

## Update the existing server configuration

Keep `/opt/cbhi/.env.production` and its current JWT secret. Add:

```dotenv
POSTGRES_DB=cbhi
POSTGRES_PASSWORD=REPLACE_WITH_ADMIN_PASSWORD
CBHI_DATABASE_PASSWORD=REPLACE_WITH_DIFFERENT_APP_PASSWORD
```

Run `openssl rand -hex 32` twice to generate different passwords. Use hex values
because the app password is embedded in the internal connection URL. Keep this
file owned by `sevvume`, mode `600`. The new Compose configuration constructs
`DATABASE_URL` for the API, so remove the old standalone `DATABASE_URL` entry to
avoid confusion. No credentials belong in GitHub or source control.

Credentials and the application role are initialized only for an empty volume.
Changing the env file later does not rotate existing database passwords. Update
passwords through a coordinated database change, never by deleting the volume.

## First startup

Use `compose.production.yaml` and `database-init.sh` from a release containing
this change. Keep them together; the script contains no credentials and should
have mode `644`. Older final releases do not include this database service.

From a checkout of this version on the production server:

```sh
make prod-db-up PROD_ENV=/opt/cbhi/.env.production
```

Without Make, place those release files in `/opt/cbhi/bootstrap` and run:

```sh
docker compose --env-file /opt/cbhi/.env.production \
  -f /opt/cbhi/bootstrap/compose.production.yaml up -d --wait database
```

Only PostgreSQL starts. **The initial CBHF schema, historical migrations,
reference data, and initial admin account are still missing from this repository.**
Obtain the reviewed SQL or dump from the database maintainer before starting the app.

## Import schema and data

Import reviewed SQL as the application role so it owns its objects:

```sh
make prod-db-import PROD_ENV=/opt/cbhi/.env.production SQL_FILE=/path/to/cbhi-schema.sql
make prod-db-shell PROD_ENV=/opt/cbhi/.env.production
```

The equivalent without Make is:

```sh
docker compose --env-file /opt/cbhi/.env.production \
  -f /opt/cbhi/bootstrap/compose.production.yaml exec -T database \
  sh -c 'exec psql -v ON_ERROR_STOP=1 -U cbhi -d "$POSTGRES_DB"' < /path/to/cbhi-schema.sql
```

For a custom-format dump into this new database:

```sh
docker compose --env-file /opt/cbhi/.env.production \
  -f /opt/cbhi/bootstrap/compose.production.yaml exec -T database \
  sh -c 'exec pg_restore --exit-on-error --no-owner --no-acl -U cbhi -d "$POSTGRES_DB"' < /path/to/cbhi.dump
```

These commands do not drop existing objects. Importing into populated databases,
SQL without transactions, privileged extensions, and dumps containing role/database
creation need a maintainer-reviewed procedure. Apply required migrations and seed
reference data/accounts in the documented order.

The pipeline starts PostgreSQL first and checks for core tables (`user`, `member`,
`scheme`, `policy`). If absent, it leaves the database running and fails before
replacing the app. Import the complete schema/data, then retry deployment. This
basic gate does not validate every migration or business workflow.

## Backups and maintenance

Before replacing app containers, the pipeline creates a private custom-format dump
at `/opt/cbhi/backups/<version>-<run>-<attempt>.dump`. Backup failure stops rollout.
Old dumps are retained. Arrange scheduled backups between releases, copy them off
host, monitor free space, and rehearse restoration into a separate database.
Same-server dumps do not protect against loss of the server or its disk.

Create an additional backup from a checkout with:

```sh
make prod-db-backup PROD_ENV=/opt/cbhi/.env.production BACKUP_FILE=/secure/backups/cbhi-before-change.dump
```

Existing files are never overwritten. Application rollback preserves the database
volume; it does not restore a dump or reverse migrations. Pipeline image pulls
update only backend/frontend. PostgreSQL patch updates and major upgrades require
a separate backup and maintenance plan; manually pulling `postgres:17-alpine`
updates the cached database image used by later deployments.

## Test the setup

```sh
make prod-db-test
make deploy-smoke
```

The real PostgreSQL test uses a uniquely named disposable volume and verifies
password login, limited privileges, persistence, backup/restore, and the published database port.
It never uses production data. Deployment fixtures check schema gating and backup
creation in addition to health-failure rollback and credential cleanup.
