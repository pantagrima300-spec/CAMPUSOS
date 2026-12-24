# Shared helpers for the backup scripts. Source this file; do not run it.
#
# Connection: either set DB_CONTAINER (a running Docker container with the PostgreSQL client tools; the
# default for local development is campusos-db-1) or set PGHOST/PGPORT and have pg_dump/pg_restore/psql
# installed. PGUSER and PGPASSWORD come from the environment and are never printed.
: "${PGUSER:=campusos}"
: "${PGDATABASE:=campusos}"

pg() { # pg <tool> [args...]  (stdin and stdout pass through)
  local tool=$1; shift
  if [ -n "${DB_CONTAINER:-}" ]; then
    docker exec -i -e PGPASSWORD="${PGPASSWORD:-}" "$DB_CONTAINER" "$tool" -U "$PGUSER" "$@"
  else
    "$tool" -U "$PGUSER" "$@"
  fi
}

# Row count of every public table in the given database, as "table<TAB>count" sorted by table name.
table_counts() {
  pg psql -d "$1" -At -F $'\t' -c "
    SELECT table_name,
           (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM %I', table_name), false, true, '')))[1]::text
    FROM information_schema.tables
    WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
    ORDER BY table_name"
}
