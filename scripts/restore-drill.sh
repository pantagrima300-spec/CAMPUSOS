#!/usr/bin/env bash
# Proves a backup restores: dumps the live database (or uses BACKUP_FILE), restores it into a throw-away
# database and compares the row count of every table plus the applied migration versions.
#   DB_CONTAINER=campusos-db-1 PGPASSWORD=... scripts/restore-drill.sh [backup.dump]
# It only creates and drops its own scratch database (campusos_drill_*); the source is read, never changed.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib-pg.sh
. "$here/lib-pg.sh"

file=${1:-${BACKUP_FILE:-}}
tmp=
if [ -z "$file" ]; then
  tmp=$(mktemp -d); file="$tmp/drill.dump"
  umask 077
  pg pg_dump -d "$PGDATABASE" -Fc --no-owner --no-privileges > "$file"
fi
[ -s "$file" ] || { echo "no backup file or it is empty: $file" >&2; exit 1; }

scratch="campusos_drill_$(date -u +%H%M%S)_$$"
cleanup() {
  pg psql -d postgres -qc "DROP DATABASE IF EXISTS $scratch WITH (FORCE)" >/dev/null 2>&1 || true
  [ -z "$tmp" ] || rm -rf "$tmp"
}
trap cleanup EXIT

pg psql -d postgres -qc "CREATE DATABASE $scratch" >/dev/null
# The vector extension must exist before the restore recreates columns of that type.
pg psql -d "$scratch" -qc "CREATE EXTENSION IF NOT EXISTS vector" >/dev/null 2>&1 || true
pg pg_restore -d "$scratch" --no-owner --no-privileges --exit-on-error < "$file"

want=$(table_counts "$PGDATABASE") ; got=$(table_counts "$scratch")
mig_want=$(pg psql -d "$PGDATABASE" -At -c "SELECT string_agg(version, ',' ORDER BY version) FROM schema_migrations")
mig_got=$(pg psql -d "$scratch" -At -c "SELECT string_agg(version, ',' ORDER BY version) FROM schema_migrations")
tables=$(printf '%s\n' "$got" | grep -c . || true)

status=0
if [ "$want" != "$got" ]; then
  echo "FAIL: row counts differ between source and restored copy:" >&2
  diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") >&2 || true
  status=1
fi
if [ "$mig_want" != "$mig_got" ]; then echo "FAIL: migration versions differ" >&2; status=1; fi
if [ "$tables" -lt 20 ]; then echo "FAIL: only $tables tables restored; the drill is not seeing a real schema" >&2; status=1; fi
if [ $status -eq 0 ]; then
  rows=$(printf '%s\n' "$got" | awk -F'\t' '{s+=$2} END {print s+0}')
  echo "restore drill OK: $tables tables, $rows rows, migrations $(printf '%s' "$mig_got" | awk -F, '{print $1".."$NF}'), identical to the source"
fi
exit $status
