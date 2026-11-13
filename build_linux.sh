#!/usr/bin/env bash

set -e


cd "$(dirname "$0")"

echo "==> Building Linux application..."

CGO_ENABLED=1 go build -o tbc ./cmd/tbc

echo "==> Build completed!"
echo "Output: $(pwd)/tbc"
