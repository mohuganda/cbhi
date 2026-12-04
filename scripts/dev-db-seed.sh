#!/usr/bin/env bash
# Development only. The official Postgres entrypoint runs this once, when it
# initialises an empty data volume. It loads the maintainer-supplied dump
# backend/db/cbhi.sql (gitignored) if present, reassigning object ownership
# from the dump author's local role to the development POSTGRES_USER.
set -euo pipefail

dump=/seed/cbhi.sql
if [ ! -f "$dump" ]; then
  echo "dev-db-seed: $dump not found; starting with an empty database"
  exit 0
fi

echo "dev-db-seed: loading $dump"
sed -E "s/OWNER TO [A-Za-z_][A-Za-z0-9_]*;/OWNER TO \"${POSTGRES_USER}\";/" "$dump" |
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" --quiet
echo "dev-db-seed: done"
