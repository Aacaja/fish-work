#!/usr/bin/env bash
set -euo pipefail

# Custom disguised executable name (default: windiag.exe for Windows x64 / amd64)
BIN_NAME="${1:-windiag.exe}"
OUT_DIR="dist"
mkdir -p "$OUT_DIR"

echo "Building Windows x64 (amd64) binary -> ${OUT_DIR}/${BIN_NAME}"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build \
  -trimpath \
  -ldflags="-s -w" \
  -o "${OUT_DIR}/${BIN_NAME}" \
  ./cmd/windiag

if [[ "${BUILD_ARM64:-0}" == "1" ]]; then
  echo "Building Windows arm64 binary -> ${OUT_DIR}/${BIN_NAME%.exe}-arm64.exe"
  CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build \
    -trimpath \
    -ldflags="-s -w" \
    -o "${OUT_DIR}/${BIN_NAME%.exe}-arm64.exe" \
    ./cmd/windiag
fi

ls -lh "${OUT_DIR}"
