#!/bin/sh
set -eu

VERSION="${1:-1.0.0}"
cd "$(dirname "$0")"
rm -rf dist
mkdir -p dist

for ARCH in amd64 arm64; do
  DIR="dist/package_${ARCH}"
  mkdir -p "$DIR"
  CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o "${DIR}/toolbox" .
  tar -czf "dist/toolbox_${VERSION}_linux_${ARCH}.tar.gz" -C "$DIR" toolbox
  rm -rf "$DIR"
done

(cd dist && sha256sum toolbox_*_linux_*.tar.gz > checksums.txt)
cat dist/checksums.txt