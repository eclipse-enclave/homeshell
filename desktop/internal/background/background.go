// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

// Package background asks, once, whether to run the daemon as a launchd
// launch agent, and shows what goes wrong with it. Only macOS has the
// question; elsewhere it is never asked.
package background

// Prefs remembers that the question was asked. Suite names a user defaults
// suite; empty is the app's own defaults.
type Prefs struct{ Suite string }

// askedKey is the user defaults key that records the question was asked.
const askedKey = "AskedAboutLaunchAgent"
