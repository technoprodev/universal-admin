#!/usr/bin/env bash
# Runs the tests.
#   scripts/test.sh          everything: Go on SQLite, MySQL and Postgres (starts their
#                            containers from tests/docker-compose.yml), then the browser tests
#   scripts/test.sh sqlite   Go on SQLite only, no Docker
#   scripts/test.sh e2e      the browser tests only (web/e2e, on SQLite)
set -euo pipefail
cd "$(dirname "$0")/.."

e2e() {
  (cd web && { [ -d node_modules ] || npm ci; } && npx playwright install chromium >/dev/null && npm run e2e)
}

case "${1:-all}" in
  sqlite) UA_TEST_MYSQL= UA_TEST_POSTGRES= exec go test ./... ;;
  e2e) e2e; exit ;;
esac

docker compose -p ua-test -f tests/docker-compose.yml up -d --wait
export UA_TEST_MYSQL="${UA_TEST_MYSQL:-mysql://root:testpass@127.0.0.1:3307/ua_test}"
export UA_TEST_POSTGRES="${UA_TEST_POSTGRES:-postgres://postgres:testpass@127.0.0.1:5433/ua_test?sslmode=disable}"
# -p 1: the engines' shared test databases can't take two packages at once.
go test -p 1 ./...
e2e
