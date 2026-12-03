#!/bin/sh
# Downloads Universal Admin's latest release for this machine into the
# current folder, checked against the release's checksums:
#
#   curl -fsSL https://universaladmin.dev/install.sh | sh
#
# Linux and macOS, Intel/AMD or ARM. Nothing is installed system-wide: move
# the program wherever you like afterwards. On Windows, download the .zip
# from https://github.com/technoprodev/universal-admin/releases/latest
set -eu

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "This script is for Linux and macOS. Downloads for every system: https://github.com/technoprodev/universal-admin/releases/latest" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  arm64 | aarch64) arch=arm64 ;;
  *) echo "No download for $(uname -m) yet. You can build it from source: https://github.com/technoprodev/universal-admin#quick-start" >&2; exit 1 ;;
esac

name="universal-admin_${os}_${arch}.tar.gz"
base="https://github.com/technoprodev/universal-admin/releases/latest/download"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $name..."
curl -fsSL -o "$tmp/$name" "$base/$name"
curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt"

want="$(grep " $name\$" "$tmp/checksums.txt" | cut -d' ' -f1)"
if command -v sha256sum >/dev/null 2>&1; then
  got="$(sha256sum "$tmp/$name" | cut -d' ' -f1)"
else
  got="$(shasum -a 256 "$tmp/$name" | cut -d' ' -f1)"
fi
if [ -z "$want" ] || [ "$want" != "$got" ]; then
  echo "The download doesn't match the release's checksum, so it was not unpacked. Try again." >&2
  exit 1
fi

tar -xzf "$tmp/$name" -C "$tmp" universal-admin
mv "$tmp/universal-admin" ./universal-admin
echo "Universal Admin $(./universal-admin version) is in this folder. Run it with your database's address:"
echo "  ./universal-admin --db sqlite:./app.db"
