#!/bin/bash
# Build script for TransferMatcher with version information

set -e

echo "🔍 Gathering version information..."

# Get git information
GIT_TAG=$(git describe --tags --abbrev=0 2>/dev/null || echo "v0.1.0")
GIT_COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
GIT_BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")
BUILD_DATE=$(date -u +"%Y-%m-%d %H:%M:%S UTC")

echo "  Version: ${GIT_TAG}"
echo "  Branch:  ${GIT_BRANCH}"
echo "  Commit:  ${GIT_COMMIT}"
echo "  Date:    ${BUILD_DATE}"
echo ""

# Build with version information
echo "🔨 Building TransferMatcher..."

~/go/bin/go build \
  -ldflags="-X 'github.com/jolmedo/billing-reader/internal/version.Version=${GIT_TAG}' \
            -X 'github.com/jolmedo/billing-reader/internal/version.GitCommit=${GIT_COMMIT}' \
            -X 'github.com/jolmedo/billing-reader/internal/version.GitBranch=${GIT_BRANCH}' \
            -X 'github.com/jolmedo/billing-reader/internal/version.BuildDate=${BUILD_DATE}'" \
  -o TransferMatcher \
  ./cmd/billing-reader

if [ $? -eq 0 ]; then
    echo "✅ Build successful: ./TransferMatcher"
    echo ""
    echo "Run with: ./TransferMatcher"
else
    echo "❌ Build failed"
    exit 1
fi
