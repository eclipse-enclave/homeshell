// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

// Package applescript builds the pieces of an AppleScript that the daemon
// hands to osascript.
package applescript

import "strings"

// Quote returns value as an AppleScript string literal, quotes included.
// Backslashes are escaped before the quotes, or the escaping would double up.
func Quote(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + value + `"`
}
