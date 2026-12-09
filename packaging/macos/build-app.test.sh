#!/usr/bin/env bash
# Copyright (C) 2026 EclipseSource GmbH and others.
#
# This program and the accompanying materials are made available under the
# terms of the MIT License, which is available in the project root.
#
# SPDX-License-Identifier: MIT

# Black-box tests for build-app.sh's check of the macOS that each binary needs,
# against small C programs built for one macOS or another.
# Run: bash packaging/macos/build-app.test.sh
set -euo pipefail

if [ "$(uname -s)" != Darwin ]; then
  echo "build-app.sh: skipped, it needs macOS"
  exit 0
fi

cd "$(dirname "${BASH_SOURCE[0]}")/../.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
pass=0
fail=0

ok() { echo "  ok: $1"; pass=$((pass + 1)); }
bad() {
  echo "  FAIL: $1"
  [ -z "${2:-}" ] || printf '%s\n' "$2" | sed 's/^/        /'
  fail=$((fail + 1))
}

# binary_for <macos>: the path of a program that needs that macOS, built on first use.
binary_for() {
  local bin="$tmp/needs-$1"
  [ -x "$bin" ] || echo 'int main(void) { return 0; }' \
    | clang -x c - "-mmacosx-version-min=$1" -o "$bin"
  echo "$bin"
}

# build_app <app-minimum> <daemon-macos> <shell-macos>: runs build-app.sh for an app
# that declares the minimum, with binaries that need the two given.
build_app() {
  touch "$tmp/icon.icns"
  MACOSX_DEPLOYMENT_TARGET="$1" bash packaging/macos/build-app.sh 1.2.3 \
    "$(binary_for "$2")" "$(binary_for "$3")" "$tmp/icon.icns" "$tmp/HomeShell.app" 2>&1
}

echo "build-app.sh"

if out=$(build_app 13.0 13.0 13.0); then
  ok "accepts binaries that need the app's minimum"
else
  bad "accepts binaries that need the app's minimum" "$out"
fi

if out=$(build_app 13.0 12.0 13.0); then
  ok "accepts a binary that runs on an older macOS too"
else
  bad "accepts a binary that runs on an older macOS too" "$out"
fi

declared=$(/usr/libexec/PlistBuddy -c 'Print :LSMinimumSystemVersion' \
  "$tmp/HomeShell.app/Contents/Info.plist" 2>&1) || true
if [ "$declared" = 13.0 ]; then
  ok "declares the minimum in Info.plist"
else
  bad "declares the minimum in Info.plist" "$declared"
fi

for later in 13.1 14.0; do
  if out=$(build_app 13.0 13.0 "$later"); then
    bad "refuses a binary that needs macOS $later (succeeded)" "$out"
  elif [[ "$out" != *"homeshell-desktop needs macOS $later"* ]]; then
    bad "refuses a binary that needs macOS $later (want it named)" "$out"
  else
    ok "refuses a binary that needs macOS $later"
  fi
done

echo
echo "passed: $pass, failed: $fail"
[ "$fail" -eq 0 ]
