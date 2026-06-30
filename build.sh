#!/usr/bin/env bash
set -euo pipefail

# Build dwhrep for Linux and Windows, then verify version output includes
# semantic version text and readable build timestamp.

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

APP_NAME="dwhrep"
OUT_DIR="$ROOT_DIR/dist"
LINUX_BIN="$OUT_DIR/${APP_NAME}-linux-amd64"
WINDOWS_BIN="$OUT_DIR/${APP_NAME}-windows-amd64.exe"
VERSION_RE='^dwhrep-go version .+ \([0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2}\)$'
BASE_VERSION="$(sed -n 's/^const version = "\(.*\)"$/\1/p' "$ROOT_DIR/main.go" | head -n1)"
BUILD_FLAGS=(-trimpath -buildvcs=false -ldflags "-s -w -buildid=")

if [[ -z "$BASE_VERSION" ]]; then
  echo "ERROR: Could not detect base version from main.go." >&2
  exit 1
fi

mkdir -p "$OUT_DIR"

echo "==> Building Linux binary"
GOWORK=off GOOS=linux GOARCH=amd64 go build "${BUILD_FLAGS[@]}" -o "$LINUX_BIN" .

echo "==> Validating Linux version format"
linux_version_output="$($LINUX_BIN --version)"
echo "    $linux_version_output"
if [[ ! "$linux_version_output" =~ $VERSION_RE ]]; then
  echo "ERROR: Linux version output format is invalid." >&2
  exit 1
fi

linux_timestamp="$(echo "$linux_version_output" | sed -E 's/^.*\(([0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}:[0-9]{2})\)$/\1/')"
linux_epoch="$(date -d "$linux_timestamp" +%s 2>/dev/null || true)"
now_epoch="$(date +%s)"
if [[ -z "$linux_epoch" ]]; then
  echo "ERROR: Could not parse Linux build timestamp from --version output." >&2
  exit 1
fi
if (( now_epoch - linux_epoch > 600 )); then
  echo "ERROR: Linux build timestamp appears stale (older than 10 minutes)." >&2
  exit 1
fi

echo "==> Building Windows binary"
GOWORK=off GOOS=windows GOARCH=amd64 go build "${BUILD_FLAGS[@]}" -o "$WINDOWS_BIN" .

echo "==> Validating Windows artifact freshness"
win_epoch="$(stat -c %Y "$WINDOWS_BIN" 2>/dev/null || true)"
if [[ -z "$win_epoch" ]]; then
  echo "ERROR: Unable to read Windows artifact timestamp." >&2
  exit 1
fi
if (( now_epoch - win_epoch > 600 )); then
  echo "ERROR: Windows build artifact appears stale (older than 10 minutes)." >&2
  exit 1
fi
if [[ "$linux_version_output" != *"$BASE_VERSION"* ]]; then
  echo "ERROR: Linux version output does not include base version from main.go." >&2
  exit 1
fi

if command -v date >/dev/null 2>&1; then
  echo "    Windows artifact time: $(date -d "@$win_epoch" '+%Y-%m-%d %H:%M:%S')"
else
  echo "    Windows artifact timestamp (epoch): $win_epoch"
fi

echo "==> Build artifacts"
ls -lh "$LINUX_BIN" "$WINDOWS_BIN"

echo "OK: Linux and Windows builds completed and version checks passed."
