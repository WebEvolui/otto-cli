#!/bin/sh
# Builds every platform into dist/<version>/ with checksums, plus dist/latest.txt and the installers.
#   scripts/build.sh v0.1.0
set -eu
ver="${1:?usage: scripts/build.sh vX.Y.Z}"
cd "$(dirname "$0")/.."
out="dist/$ver"
rm -rf "$out"; mkdir -p "$out"
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os=${target%/*}; arch=${target#*/}
  name="otto-$os-$arch"; [ "$os" = windows ] && name="$name.exe"
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=$ver" -o "$out/$name" .
  echo "built $name"
done
(cd "$out" && shasum -a 256 otto-* > checksums.txt)
printf '%s\n' "$ver" > dist/latest.txt
cp install.sh install.ps1 dist/
echo "done: dist/"
