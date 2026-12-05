#!/usr/bin/env bash
#MISE description="Verify Go source is formatted"
#MISE dir="backend"

set -euo pipefail

files=$(gofmt -l .)
if [[ -n "$files" ]]; then
  printf 'Go files need formatting:\n%s\n' "$files" >&2
  exit 1
fi
