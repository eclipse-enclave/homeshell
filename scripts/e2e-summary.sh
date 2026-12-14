#!/usr/bin/env bash
# Copyright (C) 2026 EclipseSource GmbH and others.
#
# This program and the accompanying materials are made available under the
# terms of the MIT License, which is available in the project root.
#
# SPDX-License-Identifier: MIT

# Prints a Markdown summary of a Playwright JSON report: its counts, then its
# failed and its flaky (passed only on retry) tests.
#
# Usage: e2e-summary.sh <title> <report.json>
set -euo pipefail

title=$1
report=$2

if [ ! -f "$report" ]; then
  echo "No $title report: the run did not get to the tests."
  exit 0
fi

jq -r --arg title "$title" '
  def list($status):
    [.. | objects | select(has("specs")) | .specs[] as $spec
      | $spec.tests[] | select(.status == $status)
      | "- `\($spec.file):\($spec.line)` [\(.projectName)] \($spec.title)"]
    | if length == 0 then "none" else join("\n") end;
  "## \($title)",
  "",
  "\(.stats.expected) passed, \(.stats.flaky) flaky, \(.stats.unexpected) failed, \(.stats.skipped) skipped",
  "",
  "### Failed",
  "",
  list("unexpected"),
  "",
  "### Flaky (passed on retry)",
  "",
  list("flaky")
' "$report"
