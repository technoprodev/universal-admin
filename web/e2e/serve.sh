#!/usr/bin/env bash
# Starts the app for the browser tests on a fresh copy of the test shop.
# Playwright runs this (playwright.config.js) after `npm run build`.
set -euo pipefail
cd "$(dirname "$0")/../.."
export PATH="$PATH:/usr/local/go/bin"
mkdir -p .e2e
rm -f .e2e/shop.db .e2e/.universal-admin-secret
go run ./internal/testdb/shopdb sqlite:./.e2e/shop.db
export UA_SESSION_SECRET=e2e-only-secret-that-is-long-enough-1234
exec go run ./cmd/universal-admin --config web/e2e/config.yaml
