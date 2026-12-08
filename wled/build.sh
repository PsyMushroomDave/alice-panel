#!/usr/bin/env bash
# Сборка WLED-эмулятора под aarch64 (колонка) и macOS (для проверки вёрстки).
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
OUT="$(cd "$HERE/.." && pwd)/dist"
mkdir -p "$OUT"

build() {
  local goos="$1" goarch="$2" name="$3"
  echo "building $name ..."
  CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
    go build -trimpath -ldflags="-s -w" -o "$OUT/$name" "$HERE"
  ls -lh "$OUT/$name"
}

build linux arm64 wled-station-arm64
build darwin arm64 wled-station-darwin-arm64

echo "done → $OUT"
