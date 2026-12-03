#!/usr/bin/env bash
# Assembles universaladmin.dev/try into site/try (not kept in git; the site
# workflow runs this before each deploy):
#
#   scripts/try-build.sh [version]
#
#   site/try/index.html, sw.js   the page and its relay (from try/)
#   site/try/try.wasm            Universal Admin built for the browser (cmd/try)
#   site/try/wasm_exec.js        Go's loader for it
#   site/try/sqlite/             SQLite's official WebAssembly build
#   site/try/app/assets/         the web app's files, which the iframe loads
#   site/try/samples/            Kopi Shop for "Open a sample coffee shop" (try/sample.py),
#                                and the framework guides' samples (try/frameworks.py)
#
# To try it here: scripts/try-build.sh, then serve site/ (python3 -m http.server
# -d site 8000) and open http://localhost:8000/try/.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PATH:/usr/local/go/bin"

version="${1:-dev}"
out=site/try
rm -rf "$out"
mkdir -p "$out/sqlite" "$out/app"

go generate ./web
GOOS=js GOARCH=wasm CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${version#v}" -o "$out/try.wasm" ./cmd/try
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/"

(cd try && npm ci --silent)
cp try/node_modules/@sqlite.org/sqlite-wasm/dist/{index.mjs,sqlite3.wasm,sqlite3-opfs-async-proxy.js,sqlite3-worker1.mjs} "$out/sqlite/"
cp try/index.html try/sw.js "$out/"
cp -r web/dist/assets "$out/app/assets"
mkdir -p "$out/samples"
python3 try/sample.py "$out/samples/kopi-shop.db"
python3 try/frameworks.py "$out/samples"

echo "site/try ready ($(du -sh "$out" | cut -f1))"
