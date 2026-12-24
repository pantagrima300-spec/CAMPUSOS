#!/usr/bin/env bash
# Builds a scratch database with synthetic volume, starts the API on it, runs the load tool, then drops everything.
#   DB_CONTAINER=campusos-db-1 PGPASSWORD=... scripts/loadtest/run.sh [-c 16 -d 30s]
# Uses only things already on the machine (Go, the dev PostgreSQL container). It never touches the dev or test data.
set -euo pipefail
cd "$(dirname "$0")/../.."
. scripts/lib-pg.sh
: "${DB_CONTAINER:?set DB_CONTAINER to the PostgreSQL container (scripts/lib-pg.sh)}"
: "${PGPASSWORD:?set PGPASSWORD}"
db=campusos_load; port=${LOAD_PORT:-8099}; users=${LOAD_USERS:-20}
pg psql -d postgres -qc "DROP DATABASE IF EXISTS $db WITH (FORCE)" >/dev/null
pg psql -d postgres -qc "CREATE DATABASE $db" >/dev/null
if [ -n "${LOAD_EXPLAIN:-}" ]; then
  # Log the real plan (with timings) of every statement slower than the threshold, via auto_explain.
  pg psql -d postgres -qc "ALTER DATABASE $db SET session_preload_libraries = 'auto_explain'" -c "ALTER DATABASE $db SET auto_explain.log_min_duration = '${LOAD_EXPLAIN}ms'" -c "ALTER DATABASE $db SET auto_explain.log_analyze = on" -c "ALTER DATABASE $db SET auto_explain.log_buffers = on" -c "ALTER DATABASE $db SET auto_explain.log_format = 'text'" >/dev/null
fi
trap 'kill $apipid 2>/dev/null || true; pg psql -d postgres -qc "DROP DATABASE IF EXISTS '$db' WITH (FORCE)" >/dev/null 2>&1 || true; rm -f "$bin"' EXIT
host_port=${LOAD_DB_PORT:-55432}
export DATABASE_URL="postgres://$PGUSER:$PGPASSWORD@localhost:$host_port/$db?sslmode=disable"
export JWT_SECRET="load-test-only-$(date +%s)-0123456789abcdef" CAMPUSOS_ENV=test API_HTTP_ADDR=":$port" LOG_LEVEL=error
# Limits are lifted: this measures the handlers and queries, not the rate limiter.
export API_RATE_LIMIT_RPS=1000000 API_RATE_LIMIT_BURST=1000000 API_AUTH_RATE_LIMIT_RPS=1000000 API_AUTH_RATE_LIMIT_BURST=1000000
(cd services/api && go run ./cmd/api -migrate)
bin=$(mktemp -u).exe
(cd services/api && go build -o "$bin" ./cmd/api && go build -o "${bin%.exe}-load.exe" ./cmd/loadtest)
"$bin" & apipid=$!
for i in $(seq 1 50); do curl -sf "http://localhost:$port/healthz" >/dev/null && break; sleep 0.2; done
load="${bin%.exe}-load.exe"
"$load" -base "http://localhost:$port/api/v1" -mode register -users "$users"
pg psql -d "$db" -v bg_users="${LOAD_BG_USERS:-300}" -v subjects=3 -v topics=30 -v questions=150 -v sessions=${LOAD_SESSIONS:-4} -f - < scripts/loadtest/seed.sql
explain_from=$(date -u +%Y-%m-%dT%H:%M:%SZ)
"$load" -base "http://localhost:$port/api/v1" -mode run -users "$users" "$@"
rm -f "$load"
if [ -n "${LOAD_EXPLAIN:-}" ]; then docker logs --since "$explain_from" "$DB_CONTAINER" > "${LOAD_EXPLAIN_OUT:-explain.log}" 2>&1; echo "plans written to ${LOAD_EXPLAIN_OUT:-explain.log}"; fi
