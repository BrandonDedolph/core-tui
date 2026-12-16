#!/usr/bin/env bash
# Build core-tui and the core CLI side by side in bin/ and run core-tui.
# core-tui runs that core (under sudo, in this terminal) for firmware
# writes; `go run ./cmd/core-tui` alone leaves no core beside it.
set -euo pipefail
cd "$(dirname "$0")/.."
V=github.com/BrandonDedolph/core-lib/version
LDFLAGS="-X $V.Version=$(git describe --tags --always --dirty --match 'v[0-9]*') -X $V.Product=core-tui -X $V.Repo=BrandonDedolph/core-tui"
mkdir -p bin
go build -ldflags "$LDFLAGS" -o bin/core-tui ./cmd/core-tui
go build -ldflags "$LDFLAGS" -o bin/core github.com/BrandonDedolph/core-lib/cmd/core
exec bin/core-tui "$@"
