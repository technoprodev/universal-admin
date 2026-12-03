#!/usr/bin/env bash
# Builds the downloads for one version into dist/:
#
#   scripts/release-build.sh 1.0.0
#
#   dist/universal-admin_<os>_<arch>.tar.gz   (.zip for Windows), each with the
#                                             program, the README and the LICENSE
#   dist/checksums.txt                        SHA-256 of every download
#   dist/bin/<os>_<arch>/                     the programs unpacked (the Docker
#                                             image is made from the Linux ones)
#
# The names carry no version, so "latest release" links on the site and in
# the README keep working from one release to the next. The release workflow
# (.github/workflows/release.yml) runs this; it also runs here, with Go and
# Node installed.
set -euo pipefail
cd "$(dirname "$0")/.."

version="${1:?which version? e.g. scripts/release-build.sh 1.0.0}"
version="${version#v}"
targets=(linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64)

rm -rf dist
mkdir -p dist/bin
go generate ./web

for target in "${targets[@]}"; do
  os="${target%/*}" arch="${target#*/}"
  name="universal-admin_${os}_${arch}"
  bin="universal-admin"
  [ "$os" = windows ] && bin="universal-admin.exe"
  out="dist/bin/${os}_${arch}"
  mkdir -p "$out"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$version" -o "$out/$bin" ./cmd/universal-admin
  cp README.md LICENSE "$out/"
  if [ "$os" = windows ]; then
    (cd "$out" && zip -q -9 "../../$name.zip" "$bin" README.md LICENSE)
  else
    tar -czf "dist/$name.tar.gz" -C "$out" "$bin" README.md LICENSE
  fi
  echo "built $name"
done

(cd dist && sha256sum *.tar.gz *.zip > checksums.txt)
echo "dist/ ready for $version"
