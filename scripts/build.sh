#!/bin/bash
# Build script for WaTUI

set -e

VERSION=${1:-dev}
BUILD_TIME=$(date -u '+%Y-%m-%d %H:%M:%S')
GIT_COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")

LDFLAGS="-X main.Version=$VERSION -X main.BuildTime=$BUILD_TIME -X main.GitCommit=$GIT_COMMIT"

echo "Building WaTUI v$VERSION..."
echo "  Commit: $GIT_COMMIT"
echo "  Build Time: $BUILD_TIME"
echo ""

# Build for current platform
CGO_ENABLED=0 go build \
  -ldflags "$LDFLAGS" \
  -o watui \
  ./cmd/watui

echo "✓ Built: ./watui"
