#!/usr/bin/env bash
# Writes a compressed, consistent PostgreSQL dump (custom format) to BACKUP_DIR (default ./backups).
#   DB_CONTAINER=campusos-db-1 PGPASSWORD=... scripts/backup.sh
# The dump holds every student's data: store it encrypted and access-controlled, never in the repository.
# A backup that has never been restored is not a backup: run scripts/restore-drill.sh against it.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# shellcheck source=lib-pg.sh
. "$here/lib-pg.sh"

dir=${BACKUP_DIR:-./backups}
mkdir -p "$dir"
out="$dir/${PGDATABASE}-$(date -u +%Y%m%dT%H%M%SZ).dump"
umask 077
pg pg_dump -d "$PGDATABASE" -Fc --no-owner --no-privileges > "$out"
[ -s "$out" ] || { echo "backup is empty" >&2; rm -f "$out"; exit 1; }
echo "$out"
