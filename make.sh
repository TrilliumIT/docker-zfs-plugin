#!/bin/bash
set -euo pipefail

VERSION="$(git describe --tags --always --dirty 2>/dev/null || echo dev)"

echo "Building docker-zfs-plugin ${VERSION}..."
mkdir -p bin
go build -ldflags "-X main.version=${VERSION}" -o bin/docker-zfs-plugin .
