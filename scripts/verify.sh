#!/usr/bin/env bash
# One command that runs every check the project relies on, and fails if any of them did not really run.
#   scripts/verify.sh              full run (needs PostgreSQL, see below)
#   scripts/verify.sh --no-db      skips the PostgreSQL integration tests and says so; never use this to sign off
#   scripts/verify.sh --drill      also runs the backup restore drill (needs DB_CONTAINER or PGHOST, see scripts/lib-pg.sh)
#
# PostgreSQL: set TEST_DATABASE_URL to a throw-away database (the tests create and delete their own users, and
# the migration round trip creates scratch databases, so the role needs CREATEDB). If it is unset, the URL is
# derived from DATABASE_URL in .env by switching the database name to campusos_test.
set -uo pipefail
cd "$(dirname "$0")/.."
root=$PWD

no_db=0; drill=0
for a in "$@"; do
  case "$a" in
    --no-db) no_db=1 ;;
    --drill) drill=1 ;;
    *) echo "unknown option $a" >&2; exit 2 ;;
  esac
done

redact() { sed -E 's#(://[^:]+:)[^@]+@#\1***@#'; }
declare -a results
fail=0
step() { # step <name> <command...>
  local name=$1; shift
  echo; echo "=== $name"
  if "$@"; then results+=("PASS  $name"); else results+=("FAIL  $name"); fail=1; fi
}

if [ $no_db -eq 0 ] && [ -z "${TEST_DATABASE_URL:-}" ] && [ -f .env ]; then
  url=$(grep -E '^DATABASE_URL=' .env | head -1 | cut -d= -f2- | sed -E 's/[[:space:]]+#.*$//; s/[[:space:]]+$//')
  [ -n "$url" ] && export TEST_DATABASE_URL="$(printf '%s' "$url" | sed -E 's#/campusos(\?|$)#/campusos_test\1#')"
fi
if [ $no_db -eq 0 ] && [ -z "${TEST_DATABASE_URL:-}" ]; then
  echo "TEST_DATABASE_URL is not set and could not be derived from .env." >&2
  echo "Set it, or pass --no-db to run without the integration tests (that is not a sign-off)." >&2
  exit 2
fi
[ $no_db -eq 1 ] && unset TEST_DATABASE_URL

api_checks() {
  cd "$root/services/api" || return 1
  local bad; bad=$(gofmt -l .)
  [ -z "$bad" ] || { echo "gofmt needed:"; echo "$bad"; return 1; }
  go vet ./... || return 1
  go build ./... || return 1
  local race=-race
  if ! command -v gcc >/dev/null 2>&1 || [ "$(go env CGO_ENABLED)" != 1 ]; then
    race=; echo "NOTE: no C compiler, so the race detector is off here (CI runs it)."
  fi
  go test ./... -count=1 $race -v 2>&1 | redact > "$root/.verify-api.log"
  local rc=${PIPESTATUS[0]}
  grep -E '^(FAIL|ok|---.*FAIL|panic)' "$root/.verify-api.log" | grep -v '^ok' | head -40
  if [ $rc -ne 0 ]; then echo "go test failed (full log: .verify-api.log)"; return 1; fi
  # Skips that are legitimate: they need something this script does not provide (a running code-runner with
  # Docker images). Any other skip means a test silently did not run.
  local allowed='TestJudgeAgainstRealRunner'
  local pass skipped unexpected
  pass=$(grep -c -- '^--- PASS' "$root/.verify-api.log")
  skipped=$(grep -- '^--- SKIP' "$root/.verify-api.log" | wc -l)
  unexpected=$(grep -- '^--- SKIP' "$root/.verify-api.log" | grep -Ev "$allowed" || true)
  echo "api: $pass tests passed, $skipped skipped (allowed: $allowed)"
  if [ $no_db -eq 0 ] && [ -n "$unexpected" ]; then
    echo "FAIL: tests were skipped although a database was configured:"
    echo "$unexpected" | head -20
    return 1
  fi
}
runner_checks() {
  cd "$root/services/code-runner" || return 1
  [ -z "$(gofmt -l .)" ] || { gofmt -l .; return 1; }
  go vet ./... && go test ./... -count=1
}
js_checks() {
  cd "$root" || return 1
  npm run typecheck && npm test && npm run web:build
}

step "api: gofmt, vet, build, tests with race detector (integration tests must not skip)" api_checks
step "code-runner: gofmt, vet, tests" runner_checks
step "javascript: typecheck, tests, web build" js_checks
if [ $drill -eq 1 ]; then step "backup restore drill" bash "$root/scripts/restore-drill.sh"; fi

echo; echo "=== summary"
printf '%s\n' "${results[@]}"
[ $no_db -eq 1 ] && echo "NOTE: --no-db was used, so the PostgreSQL integration tests did not run."
exit $fail
