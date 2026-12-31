#!/usr/bin/env bash
# Gate: gofmt, design check, build, vet, golangci-lint and race tests. Contract:
# Gate contract: step lines, one counts line and a final gate: line.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

step() { printf 'step: %s\n' "$*"; }
verdict_unverified() {
    printf '%s\n' "$*" >&2
    echo "gate: unverified"
    exit 2
}

command -v go >/dev/null 2>&1 ||
    verdict_unverified "go: not installed on this workstation"

failed() {
    echo "gate: failed"
    exit 1
}

step "gofmt"
unformatted="$(gofmt -l .)"
if [[ -n "$unformatted" ]]; then
    echo "gofmt: these files need formatting:" >&2
    echo "$unformatted" >&2
    failed
fi

step "design check"
if command -v designstudio >/dev/null 2>&1 && designstudio check --help >/dev/null 2>&1; then
    ./scripts/design.sh check || failed
else
    echo "designstudio not installed; checking committed internal/ui/tokens_gen.go only"
fi

step "go build"
CGO_ENABLED=1 go build -tags migrated_fynedo ./... || failed

step "go vet"
CGO_ENABLED=1 go vet -tags migrated_fynedo ./... || failed

step "golangci-lint"
command -v golangci-lint >/dev/null 2>&1 ||
    verdict_unverified "golangci-lint: not installed on this workstation (install golangci-lint 2.x with: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest)"
golangci-lint run --max-same-issues=0 --max-issues-per-linter=0 ./... || failed

step "go test -race -cover ./..."
salida="$(mktemp)"
cov="$(mktemp)"
trap 'rm -f "$salida" "$cov"' EXIT
set +e
CGO_ENABLED=1 go test -race -tags migrated_fynedo -covermode=atomic -coverprofile="$cov" "$@" ./... 2>&1 | tee "$salida"
codigo=${PIPESTATUS[0]}
set -e

# The coverage profile is merged across packages; its total is a floor, not a
# target, and a total below it fails the gate like a red test.
COVERAGE_FLOOR=75
cov_bad=0
if [[ -s "$cov" ]]; then
    total="$(go tool cover -func="$cov" | awk '/^total:/ {print $3}')"
    if [[ -n "$total" ]]; then
        printf 'coverage: %s of statements\n' "$total"
        pct="${total%\%}"
        if ! awk -v p="$pct" -v floor="$COVERAGE_FLOOR" 'BEGIN { exit !(p >= floor) }'; then
            echo "coverage: $total below floor ${COVERAGE_FLOOR}% (raise tests or explain lowering it in AGENTS.md)" >&2
            cov_bad=1
        fi
    fi
else
    echo "coverage: no profile produced by go test" >&2
    cov_bad=1
fi

pasados=$(grep -cE '^ok[[:space:]]+\S+' "$salida" || true)
fallidos=$(grep -cE '^FAIL[[:space:]]+\S+' "$salida" || true)
printf 'packages: %s passed, %s failed\n' "${pasados:-0}" "${fallidos:-0}"
if [[ "$codigo" -ne 0 || "$cov_bad" -ne 0 ]]; then
    echo "gate: failed"
    exit 1
fi
echo "gate: ok"
