#!/usr/bin/env bash
# Copyright (C) 2026 EclipseSource GmbH and others.
#
# This program and the accompanying materials are made available under the
# terms of the MIT License, which is available in the project root.
#
# SPDX-License-Identifier: MIT

# Tests for e2e-summary.sh against a hand-made Playwright JSON report.
# Run: bash scripts/e2e-summary.test.sh
set -euo pipefail

scripts="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
tmproot=$(mktemp -d)
trap 'rm -rf "$tmproot"' EXIT
pass=0
fail=0

check() {
  local label="$1" want="$2" got="$3"
  if [[ "$got" == "$want" ]]; then
    echo "  ok: $label"
    pass=$((pass + 1))
  else
    echo "  FAIL: $label"
    diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") | sed 's/^/        /' || true
    fail=$((fail + 1))
  fi
}

# Suites nest, and a spec's tests carry its project and status.
cat >"$tmproot/report.json" <<'EOF'
{
  "stats": { "expected": 1, "flaky": 1, "unexpected": 1, "skipped": 2 },
  "suites": [
    {
      "title": "a.spec.ts",
      "specs": [
        { "file": "a.spec.ts", "line": 3, "title": "passes",
          "tests": [{ "projectName": "api", "status": "expected" }] }
      ],
      "suites": [
        {
          "title": "group",
          "specs": [
            { "file": "a.spec.ts", "line": 9, "title": "fails",
              "tests": [{ "projectName": "api", "status": "unexpected" }] },
            { "file": "a.spec.ts", "line": 12, "title": "flakes",
              "tests": [{ "projectName": "ui", "status": "flaky" }] }
          ]
        }
      ]
    }
  ]
}
EOF

check 'lists the counts, then failed and flaky tests' "## Some results

1 passed, 1 flaky, 1 failed, 2 skipped

### Failed

- \`a.spec.ts:9\` [api] fails

### Flaky (passed on retry)

- \`a.spec.ts:12\` [ui] flakes" "$(bash "$scripts/e2e-summary.sh" 'Some results' "$tmproot/report.json")"

cat >"$tmproot/green.json" <<'EOF'
{
  "stats": { "expected": 1, "flaky": 0, "unexpected": 0, "skipped": 0 },
  "suites": [
    { "title": "a.spec.ts",
      "specs": [{ "file": "a.spec.ts", "line": 3, "title": "passes",
        "tests": [{ "projectName": "api", "status": "expected" }] }] }
  ]
}
EOF

check 'says none when nothing failed or flaked' "## Green

1 passed, 0 flaky, 0 failed, 0 skipped

### Failed

none

### Flaky (passed on retry)

none" "$(bash "$scripts/e2e-summary.sh" Green "$tmproot/green.json")"

check 'says so when there is no report' \
  'No Missing report: the run did not get to the tests.' \
  "$(bash "$scripts/e2e-summary.sh" Missing "$tmproot/none.json")"

echo "passed: $pass, failed: $fail"
[ "$fail" -eq 0 ]
