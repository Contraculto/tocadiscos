#!/usr/bin/env bash
# design.sh generate|check: DESIGN.md to internal/ui/tokens_gen.go.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."
accion="${1:-check}"
command -v designstudio >/dev/null 2>&1 ||
    { echo "designstudio: not installed on PATH (needed only to regenerate tokens_gen.go from docs/design/DESIGN.md)" >&2; exit 2; }
designstudio check --help >/dev/null 2>&1 ||
    { echo "designstudio: missing check subcommand on PATH" >&2; exit 2; }
exec designstudio "$accion" .
