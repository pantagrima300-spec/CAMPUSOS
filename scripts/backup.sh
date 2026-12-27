#!/usr/bin/env bash
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
. "$here/lib-pg.sh"

dir=${BACKUP_DIR:-./backups}
mkdir -p "$dir"
out="$dir/${PGDATABASE}-$(date -u +%Y%m%dT%H%M%SZ).dump"
umask 077
pg pg_dump -d "$PGDATABASE" -Fc --no-owner --no-privileges > "$out"
[ -s "$out" ] || { echo "backup is empty" >&2; rm -f "$out"; exit 1; }
echo "$out"
