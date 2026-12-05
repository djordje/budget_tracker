#!/usr/bin/env bash
#MISE description="Verify Go HTML templates are formatted"
#MISE dir="backend"

set -euo pipefail

files=$(gotmplfmt -l web/templates/*.html)
if [[ -n "$files" ]]; then
  printf 'HTML templates need formatting (run mise run format:html):\n%s\n' "$files" >&2
  exit 1
fi
