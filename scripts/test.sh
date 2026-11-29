#!/usr/bin/env bash
# Runs the Go tests. With no argument: SQLite, MySQL and Postgres (starts the
# test databases from tests/docker-compose.yml). With "sqlite": no Docker.
set -euo pipefail
cd "$(dirname "$0")/.."

if [[ "${1:-all}" == "sqlite" ]]; then
  UA_TEST_MYSQL= UA_TEST_POSTGRES= exec go test ./...
fi

docker compose -p ua-test -f tests/docker-compose.yml up -d --wait
export UA_TEST_MYSQL="${UA_TEST_MYSQL:-mysql://root:testpass@127.0.0.1:3307/ua_test}"
export UA_TEST_POSTGRES="${UA_TEST_POSTGRES:-postgres://postgres:testpass@127.0.0.1:5433/ua_test?sslmode=disable}"
# -p 1: the engines' shared test databases can't take two packages at once.
exec go test -p 1 ./...
