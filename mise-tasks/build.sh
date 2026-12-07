#!/usr/bin/env bash
#MISE description="Build the server and migration executable"
#MISE depends=["assets:build"]
#MISE dir="backend"

set -euo pipefail

version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
mkdir -p ../bin
go build -trimpath \
  -ldflags "-s -w -X budgettracker/internal/version.Version=$version" \
  -o ../bin/budget-tracker ./cmd/budget-tracker
