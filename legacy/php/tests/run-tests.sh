#!/usr/bin/env bash
# Universal Admin - Integration Test Runner
#
# Usage:
#   ./tests/run-tests.sh              # spins up Docker, runs all 3 drivers, tears down
#   ./tests/run-tests.sh sqlite       # SQLite only (no Docker)
#   ./tests/run-tests.sh mysql        # MySQL only (uses Docker defaults)
#   ./tests/run-tests.sh pgsql        # PostgreSQL only (uses Docker defaults)
#
# Override connection via env vars (skips Docker for that driver):
#   MYSQL_HOST=myhost MYSQL_PORT=3306 MYSQL_USER=root MYSQL_PASS=secret MYSQL_DB=mydb
#   PGSQL_HOST=myhost PGSQL_PORT=5432 PGSQL_USER=postgres PGSQL_PASS=secret PGSQL_DB=mydb

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TEST_FILE="$SCRIPT_DIR/test.php"
COMPOSE_FILE="$SCRIPT_DIR/docker-compose.yml"

MYSQL_HOST="${MYSQL_HOST:-127.0.0.1}"
MYSQL_PORT="${MYSQL_PORT:-3307}"
MYSQL_USER="${MYSQL_USER:-root}"
MYSQL_PASS="${MYSQL_PASS:-testpass}"
MYSQL_DB="${MYSQL_DB:-ua_test}"

PGSQL_HOST="${PGSQL_HOST:-127.0.0.1}"
PGSQL_PORT="${PGSQL_PORT:-5433}"
PGSQL_USER="${PGSQL_USER:-postgres}"
PGSQL_PASS="${PGSQL_PASS:-testpass}"
PGSQL_DB="${PGSQL_DB:-ua_test}"

DRIVER="${1:-all}"
FAILED=0
DOCKER_STARTED=0

run_sqlite() {
    echo ""
    echo "┌─────────────────────────────────────┐"
    echo "│  Driver: SQLite (in-memory)         │"
    echo "└─────────────────────────────────────┘"
    php "$TEST_FILE" sqlite || FAILED=1
}

run_mysql() {
    echo ""
    echo "┌─────────────────────────────────────┐"
    echo "│  Driver: MySQL                      │"
    echo "└─────────────────────────────────────┘"
    php "$TEST_FILE" mysql "$MYSQL_HOST" "$MYSQL_PORT" "$MYSQL_USER" "$MYSQL_PASS" "$MYSQL_DB" || FAILED=1
}

run_pgsql() {
    echo ""
    echo "┌─────────────────────────────────────┐"
    echo "│  Driver: PostgreSQL                 │"
    echo "└─────────────────────────────────────┘"
    php "$TEST_FILE" pgsql "$PGSQL_HOST" "$PGSQL_PORT" "$PGSQL_USER" "$PGSQL_PASS" "$PGSQL_DB" || FAILED=1
}

start_docker() {
    echo "Starting Docker containers..."
    docker compose -f "$COMPOSE_FILE" up -d --wait
    DOCKER_STARTED=1
    echo "Containers ready."
}

stop_docker() {
    if [ "$DOCKER_STARTED" -eq 1 ]; then
        echo ""
        echo "Stopping Docker containers..."
        docker compose -f "$COMPOSE_FILE" down
    fi
}

trap stop_docker EXIT

case "$DRIVER" in
    sqlite)
        run_sqlite
        ;;
    mysql)
        start_docker
        run_mysql
        ;;
    pgsql)
        start_docker
        run_pgsql
        ;;
    all)
        start_docker
        run_sqlite
        run_mysql
        run_pgsql
        ;;
    *)
        echo "Usage: $0 [all|sqlite|mysql|pgsql]"
        exit 1
        ;;
esac

echo ""
if [ "$FAILED" -eq 1 ]; then
    echo "One or more drivers had failures."
    exit 1
else
    echo "All drivers passed."
    exit 0
fi
