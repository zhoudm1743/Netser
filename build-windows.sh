#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

if ! command -v x86_64-w64-mingw32-gcc >/dev/null 2>&1; then
	echo "需要 MinGW-w64 交叉编译器: x86_64-w64-mingw32-gcc" >&2
	exit 1
fi

mkdir -p dist
CGO_ENABLED=1 GOOS=windows GOARCH=amd64 CC=x86_64-w64-mingw32-gcc \
	go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/netser.exe .
echo "built dist/netser.exe"
