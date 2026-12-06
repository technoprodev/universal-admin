#!/usr/bin/env bash
# Runs the tests, fastest first. Three layers, held together by one API
# contract (internal/api/contract.json):
#   Go     the server, on SQLite, MySQL, Postgres and SQL Server; every response checked against the contract
#   web    the Vue app alone, on fake answers that are checked against the same contract
#   e2e    the real app on the real server in a browser, desktop and phone (web/e2e)
#
#   scripts/test.sh          all three (starts the MySQL, Postgres and SQL Server containers, tests/docker-compose.yml)
#   scripts/test.sh sqlite   Go on SQLite only, no Docker
#   scripts/test.sh web      the Vue tests only
#   scripts/test.sh e2e      the browser tests only
set -euo pipefail
cd "$(dirname "$0")/.."

deps() { [ -d web/node_modules ] || (cd web && npm ci); }
web() { deps && (cd web && npm test); }
e2e() { deps && (cd web && npx playwright install chromium >/dev/null && npm run e2e); }

case "${1:-all}" in
  sqlite) UA_TEST_MYSQL= UA_TEST_POSTGRES= UA_TEST_SQLSERVER= exec go test ./... ;;
  web) web; exit ;;
  e2e) e2e; exit ;;
esac

docker compose -p ua-test -f tests/docker-compose.yml up -d --wait
export UA_TEST_MYSQL="${UA_TEST_MYSQL:-mysql://root:testpass@127.0.0.1:3307/ua_test}"
export UA_TEST_POSTGRES="${UA_TEST_POSTGRES:-postgres://postgres:testpass@127.0.0.1:5433/ua_test?sslmode=disable}"
export UA_TEST_SQLSERVER="${UA_TEST_SQLSERVER:-sqlserver://sa:TestPass_123@127.0.0.1:1434/ua_test}"
# -p 1: the engines' shared test databases can't take two packages at once.
go test -p 1 ./...
web
e2e
