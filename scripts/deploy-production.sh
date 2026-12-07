#!/usr/bin/env bash
# Runs on the Linux production server. Registry token arrives only on stdin.
set -euo pipefail
umask 077
deploy_path=${1:?Deployment directory required}
tag=${2:?Release tag required}
registry_user=${3:?Registry username required}
deployment_id=${4:?Deployment ID required}
health_url=${5:-}
incoming=$(cd "$(dirname "$0")" && pwd -P)
[[ "$deploy_path" =~ ^/[A-Za-z0-9/_-]+$ && "$deploy_path" != / && "$deploy_path" != *..* ]]
[[ "$tag" =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$ ]]
[[ "$deployment_id" =~ ^[0-9]+-[0-9]+$ ]]
deploy_path=$(cd "$deploy_path" && pwd -P)
test "$deploy_path" != /
test -s "$deploy_path/.env.production" || { echo 'Missing server .env.production.' >&2; exit 1; }
if [ -e "$deploy_path/current" ] && [ ! -L "$deploy_path/current" ]; then
  echo 'Deployment current path must be a symlink, not a regular file or directory.' >&2
  exit 1
fi
exec 9>"$deploy_path/.deploy.lock"
flock -n 9 || { echo 'Another server deployment is active.' >&2; exit 1; }
docker compose version >/dev/null
test -s "$incoming/compose.production.yaml"
test -s "$incoming/compose.images.json"
test -s "$incoming/release.json"
credentials=$(mktemp -d)
trap 'rm -rf "$credentials"' EXIT
export DOCKER_CONFIG="$credentials"
IFS= read -r registry_token
printf '%s' "$registry_token" | docker login ghcr.io --username "$registry_user" --password-stdin
unset registry_token
mkdir -p "$deploy_path/releases"
target="$deploy_path/releases/$tag-$deployment_id"
test ! -e "$target" || { echo 'Deployment ID already exists; retry the workflow with a new attempt.' >&2; exit 1; }
previous=""
if [ -L "$deploy_path/current" ]; then
  previous=$(readlink -f "$deploy_path/current")
  [[ "$previous" == "$deploy_path/releases/"* ]]
  test -s "$previous/compose.production.yaml"
  test -s "$previous/compose.images.json"
fi
mv "$incoming" "$target"
export IMAGE_TAG="$tag"
compose_at() {
  local directory=$1
  shift
  docker compose --project-name cbhi-production --env-file "$deploy_path/.env.production" \
    -f "$directory/compose.production.yaml" -f "$directory/compose.images.json" "$@"
}
verify() {
  compose_at "$1" exec -T backend wget --quiet --tries=1 --timeout=5 -O- http://127.0.0.1:8080/health &&
  compose_at "$1" exec -T frontend wget --quiet --tries=1 --timeout=5 -O- http://127.0.0.1:8080/healthz &&
  { [ -z "$health_url" ] || curl --fail --silent --show-error --retry 5 --retry-delay 3 \
      --retry-connrefused --max-time 15 "$health_url"; }
}
compose_at "$target" config --quiet
compose_at "$target" pull backend frontend
if compose_at "$target" config --services | grep -qx database; then
  chmod 644 "$target/database-init.sh"
  compose_at "$target" up -d --wait --wait-timeout 120 database
  schema_ready=$(compose_at "$target" exec -T database sh -c 'exec psql -U cbhi -d "$POSTGRES_DB" -At -v ON_ERROR_STOP=1' <<'SQL'
SELECT (to_regclass('"user"') IS NOT NULL AND to_regclass('member') IS NOT NULL AND to_regclass('scheme') IS NOT NULL AND to_regclass('policy') IS NOT NULL)::int;
SQL
  )
  if [ "$schema_ready" != 1 ]; then
    echo 'PostgreSQL is running, but the CBHF schema is missing. Import the reviewed schema before retrying deployment.' >&2
    exit 1
  fi
  mkdir -p "$deploy_path/backups"
  backup="$deploy_path/backups/$tag-$deployment_id.dump"
  compose_at "$target" exec -T database sh -c 'exec pg_dump -U cbhi -d "$POSTGRES_DB" -Fc' > "$backup.partial"
  mv "$backup.partial" "$backup"
  echo 'Pre-deployment database backup saved on the server.'
fi
# Apply the release's pending migrations before switching; on failure the previous containers keep running.
if ! compose_at "$target" run --rm --no-TTY backend api migrate up; then
  echo "Migration failed; the previous deployment is still running. Fix the schema (see backups/) and run make prod-migrate-version." >&2
  exit 1
fi
if compose_at "$target" up -d --wait --wait-timeout 120 && verify "$target"; then
  ln -s "$target" "$deploy_path/.current-$deployment_id"
  mv -Tf "$deploy_path/.current-$deployment_id" "$deploy_path/current"
  if [ -n "$previous" ]; then ln -sfn "$previous" "$deploy_path/previous"; fi
  echo "Deployed $tag successfully."
else
  compose_at "$target" ps
  if [ -n "$previous" ]; then
    echo 'Deployment failed; restoring previous managed images.' >&2
    if compose_at "$previous" up -d --wait --wait-timeout 120 && verify "$previous"; then
      echo 'Previous deployment restored.' >&2
    else
      echo 'Rollback failed; operator intervention is required.' >&2
    fi
  else
    echo 'Deployment failed; no previous managed deployment is available for rollback.' >&2
  fi
  exit 1
fi
