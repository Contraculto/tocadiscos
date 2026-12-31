#!/usr/bin/env bash
# Build bin/tocadiscos with version stamping. Linux only (Fyne needs cgo + GL headers).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || true)}"
VERSION="${VERSION:-dev}"
mkdir -p bin
echo "step: build bin/tocadiscos ($VERSION)"
CGO_ENABLED=1 go build -tags migrated_fynedo -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" -o bin/tocadiscos ./cmd/tocadiscos
echo "ok bin/tocadiscos"
echo "verdict: built bin/tocadiscos ($VERSION)"
