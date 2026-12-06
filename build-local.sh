#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

mkdir -p dist
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/netser .
echo "built dist/netser"
