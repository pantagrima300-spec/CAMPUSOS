: "${PGUSER:=campusos}"
: "${PGDATABASE:=campusos}"

pg() {
  local tool=$1; shift
  if [ -n "${DB_CONTAINER:-}" ]; then
    docker exec -i -e PGPASSWORD="${PGPASSWORD:-}" "$DB_CONTAINER" "$tool" -U "$PGUSER" "$@"
  else
    "$tool" -U "$PGUSER" "$@"
  fi
}

table_counts() {
  pg psql -d "$1" -At -F $'\t' -c "
    SELECT table_name,
           (xpath('/row/c/text()', query_to_xml(format('SELECT count(*) AS c FROM %I', table_name), false, true, '')))[1]::text
    FROM information_schema.tables
    WHERE table_schema = 'public' AND table_type = 'BASE TABLE'
    ORDER BY table_name"
}
