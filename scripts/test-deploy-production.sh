#!/usr/bin/env bash
# Linux filesystem/rollback integration test. Docker operations inside the fixture
# are controlled; no production server, credentials, or real application DB is used.
set -euo pipefail
repository=$(cd "$(dirname "$0")/.." && pwd)
fixture=$(mktemp -d /tmp/cbhi-deploy-test-XXXXXXXX)
trap 'rm -rf "$fixture"' EXIT
mkdir -p "$fixture/bin" "$fixture/production"
export DOCKER_LOG="$fixture/docker.log" CREDENTIALS_PATH="$fixture/credentials-path"
export PATH="$fixture/bin:$PATH"
cat > "$fixture/bin/docker" <<'DOCKER'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "$DOCKER_LOG"
if [ "$1" = login ]; then
  cat >/dev/null
  printf '%s\n' "$DOCKER_CONFIG" > "$CREDENTIALS_PATH"
  exit 0
fi
case " $* " in
  *' config --services '*) [ "${TEST_DATABASE:-0}" != 1 ] || echo database; exit 0 ;;
  *' psql '*) if [ "${TEST_SCHEMA_MISSING:-0}" = 1 ]; then echo 0; else echo 1; fi; exit 0 ;;
  *' pg_dump '*) echo fixture-db-dump; exit 0 ;;
esac
case " $* " in
  *v1.0.1-*' exec '*) exit 1 ;;
  *v1.0.3-*' pull '*) exit 1 ;;
esac
DOCKER
chmod +x "$fixture/bin/docker"
printf 'DATABASE_URL=fixture-only\n' > "$fixture/production/.env.production"
run_deploy() {
  local tag=$1 id=$2
  local incoming="$fixture/production/.incoming-$id"
  mkdir -p "$incoming"
  cp "$repository/scripts/deploy-production.sh" "$incoming/"
  cp "$repository/database-init.sh" "$incoming/"
  printf 'services: {}\n' > "$incoming/compose.production.yaml"
  printf '{}\n' > "$incoming/compose.images.json"
  printf '{}\n' > "$incoming/release.json"
  printf 'fixture-token-never-log\n' | bash "$incoming/deploy-production.sh" \
    "$fixture/production" "$tag" fixture "$id" > "$fixture/output-$id" 2>&1
}
run_deploy v1.0.0 1-1
test "$(readlink -f "$fixture/production/current")" = "$fixture/production/releases/v1.0.0-1-1"
test ! -e "$(cat "$CREDENTIALS_PATH")"
if run_deploy v1.0.1 2-1; then echo 'Expected failed rollout.' >&2; exit 1; fi
test "$(readlink -f "$fixture/production/current")" = "$fixture/production/releases/v1.0.0-1-1"
grep -q 'Previous deployment restored' "$fixture/output-2-1"
test ! -e "$(cat "$CREDENTIALS_PATH")"
run_deploy v1.0.2 3-1
test "$(readlink -f "$fixture/production/current")" = "$fixture/production/releases/v1.0.2-3-1"
test "$(readlink -f "$fixture/production/previous")" = "$fixture/production/releases/v1.0.0-1-1"
if run_deploy v1.0.3 4-1; then echo 'Expected failed image pull.' >&2; exit 1; fi
test "$(readlink -f "$fixture/production/current")" = "$fixture/production/releases/v1.0.2-3-1"
test ! -e "$(cat "$CREDENTIALS_PATH")"
export TEST_DATABASE=1 TEST_SCHEMA_MISSING=1
if run_deploy v1.0.4 5-1; then echo 'Expected empty-schema gate failure.' >&2; exit 1; fi
test "$(readlink -f "$fixture/production/current")" = "$fixture/production/releases/v1.0.2-3-1"
grep -q 'CBHF schema is missing' "$fixture/output-5-1"
export TEST_SCHEMA_MISSING=0
run_deploy v1.0.5 6-1
test "$(readlink -f "$fixture/production/current")" = "$fixture/production/releases/v1.0.5-6-1"
grep -qx fixture-db-dump "$fixture/production/backups/v1.0.5-6-1.dump"
if grep -q fixture-token-never-log "$fixture"/output-* "$DOCKER_LOG"; then
  echo 'Registry token leaked into test output.' >&2; exit 1
fi
echo 'Deployment rollout, rollback, pull-failure, and credential cleanup tests passed.'
