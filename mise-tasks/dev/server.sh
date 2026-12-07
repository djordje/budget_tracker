#!/usr/bin/env bash
#MISE description="Rebuild and restart the development server on source changes"
#MISE hide=true
#MISE dir="backend"

set -euo pipefail

mkdir -p bin
export WEB_STATIC_DIR="$PWD/web/static"

# Watch only the inputs that need a restart: Go source (including the embed
# files), templates, module files, and migrations. Generated assets and
# node_modules are excluded so Tailwind output does not churn the watcher.
watchexec --restart --no-meta \
  -w cmd -w internal -w web -w db -w go.mod -w go.sum \
  --exts go,html,mod,sum,sql -- \
  'go build -o bin/dev-server ./cmd/budget-tracker && exec ./bin/dev-server serve'
