#!/usr/bin/env bash
set -euo pipefail
# Isolated disposable database: never connects to the configured application DB.
run_id="cbhi-smoke-${RANDOM}-$$"
cleanup() {
  docker rm -fv "$run_id-frontend" "$run_id-backend" "$run_id-db" >/dev/null 2>&1 || true
  docker network rm "$run_id" >/dev/null 2>&1 || true
}
trap cleanup EXIT
docker network create "$run_id" >/dev/null
docker run -d --name "$run_id-db" --network "$run_id" --network-alias database \
  -e POSTGRES_PASSWORD=smoke-only-password postgres:17-alpine >/dev/null
for attempt in {1..60}; do
  if docker exec "$run_id-db" pg_isready -h 127.0.0.1 -U postgres >/dev/null 2>&1; then break; fi
  sleep 1
done
docker exec "$run_id-db" pg_isready -h 127.0.0.1 -U postgres
docker run -d --name "$run_id-backend" --network "$run_id" --network-alias backend \
  --read-only --cap-drop ALL --security-opt no-new-privileges --tmpfs /tmp \
  -e APP_ENV=production -e JWT_SECRET=smoke-only-secret-at-least-32-characters \
  -e DATABASE_URL='postgres://postgres:smoke-only-password@database:5432/postgres?sslmode=disable' \
  "${BACKEND_IMAGE:-cbhi-backend:smoke}" >/dev/null
for attempt in {1..60}; do
  if docker exec "$run_id-backend" wget -qO- http://127.0.0.1:8080/health; then break; fi
  sleep 1
done
docker exec "$run_id-backend" wget -qO- http://127.0.0.1:8080/health
docker run -d --name "$run_id-frontend" --network "$run_id" \
  --read-only --cap-drop ALL --security-opt no-new-privileges --tmpfs /tmp \
  -p 127.0.0.1::8080 "${FRONTEND_IMAGE:-cbhi-frontend:smoke}" >/dev/null
port=$(docker port "$run_id-frontend" 8080/tcp | head -1)
for attempt in {1..30}; do
  if curl -fsS "http://$port/healthz" >/dev/null; then break; fi
  sleep 1
done
curl -fsS "http://$port/healthz"
curl -fsS "http://$port/" | grep -q '<div id="root">'
curl -fsS "http://$port/members" | grep -q '<div id="root">'
curl -fsSI "http://$port/" | grep -qi "^content-security-policy: default-src 'self'; script-src 'self';"
curl -fsSI "http://$port/members" | grep -qi "^content-security-policy: .*frame-ancestors 'none'"
# An authenticated endpoint must be routed to Go and return 401, not SPA HTML.
test "$(curl -s -o /dev/null -w '%{http_code}' "http://$port/api/v1/auth/me")" = 401
test "$(docker inspect -f '{{.Config.User}}' "$run_id-backend")" = app
test "$(docker inspect -f '{{.Config.User}}' "$run_id-frontend")" = nginx
echo 'Production container smoke tests passed.'
