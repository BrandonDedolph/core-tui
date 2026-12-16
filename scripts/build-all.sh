#!/usr/bin/env bash
# Build core-tui and the core CLI it runs for elevated writes, for every
# platform, into dist/, with a <name>.sha256 beside each — the layout a
# release carries and that both programs' self-update looks for.
#
# core is built from core-lib at the version go.mod pins, stamped as
# core-tui's: its self-update then comes from core-tui's releases and
# replaces the core-tui beside it.
set -euo pipefail
cd "$(dirname "$0")/.."
export GOWORK=off CGO_ENABLED=0

VERSION=${VERSION:-$(git describe --tags --always --dirty --match 'v[0-9]*')}
COMMIT=$(git rev-parse --short HEAD)
DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ)
V=github.com/BrandonDedolph/core-lib/version
LDFLAGS="-s -w -X $V.Version=$VERSION -X $V.Commit=$COMMIT -X $V.Date=$DATE -X $V.Product=core-tui -X $V.Repo=BrandonDedolph/core-tui"
TARGETS=${TARGETS:-"linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64"}

rm -rf dist && mkdir dist
for t in $TARGETS; do
  os=${t%/*}; arch=${t#*/}; ext=""
  [ "$os" = windows ] && ext=.exe
  for prog in core-tui core; do
    pkg=./cmd/core-tui
    [ "$prog" = core ] && pkg=github.com/BrandonDedolph/core-lib/cmd/core
    name=$prog-$os-$arch$ext
    GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$LDFLAGS" -o "dist/$name" "$pkg"
    (cd dist && sha256sum "$name" > "$name.sha256")
  done
done
ls -1 dist
