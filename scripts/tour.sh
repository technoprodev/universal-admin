#!/usr/bin/env bash
# The tour: one database that uses everything (tour/postgres.sql), opened
# at five levels of setup, from nothing to every setting. Each start loads
# the tour afresh, so whatever was changed last time is back as it was.
#
#   scripts/tour.sh 1   just a URL with an account in it: straight in, zero config
#   scripts/tour.sh 2   a URL without the account: the login page
#   scripts/tour.sh 3   a URL without a database: log in, then pick one
#   scripts/tour.sh 4   tour/4-touched.yaml: a few settings by hand
#   scripts/tour.sh 5   tour/5-everything.yaml: every setting once
#
# Accounts (demo passwords, this machine only): tour_owner / tour-owner
# (owns everything, manages accounts), tour_ana / tour-ana (a staff
# member), tour_budi / tour-budi (three columns of one table).
# It uses the Postgres the tests use (tests/docker-compose.yml, port 5433).
# LISTEN=127.0.0.1:9000 picks another address.
set -euo pipefail
cd "$(dirname "$0")/.."

level="${1:-1}"
server=127.0.0.1:5433
case "$level" in
  1) args=(--db "postgres://tour_owner:tour-owner@$server/tour?sslmode=disable"); what="no config: straight in as tour_owner" ;;
  2) args=(--db "postgres://$server/tour?sslmode=disable"); what="no config: log in (tour_owner, tour_ana or tour_budi)" ;;
  3) args=(--db "postgres://$server?sslmode=disable"); what="no config: log in, then pick the tour" ;;
  4) args=(--config tour/4-touched.yaml); what="tour/4-touched.yaml: log in; a few settings by hand" ;;
  5) args=(--config tour/5-everything.yaml); what="tour/5-everything.yaml: log in, pick; every setting once" ;;
  *) echo "Which level? 1 to 5 (see the top of scripts/tour.sh)" >&2; exit 2 ;;
esac

compose=(docker compose -p ua-test -f tests/docker-compose.yml)
"${compose[@]}" up -d --wait pgsql >/dev/null
psql() { "${compose[@]}" exec -T pgsql psql -v ON_ERROR_STOP=1 -U postgres -q "$@"; }
psql -tAc "SELECT 1 FROM pg_database WHERE datname = 'tour'" | grep -q 1 || psql -c "CREATE DATABASE tour"
psql -d tour < tour/postgres.sql
[ -f web/dist/index.html ] || (cd web && npm ci && npm run build)

echo "Tour level $level, $what"
exec go run ./cmd/universal-admin "${args[@]}" --listen "${LISTEN:-127.0.0.1:8080}"
