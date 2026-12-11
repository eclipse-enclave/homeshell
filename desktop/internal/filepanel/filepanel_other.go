// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

//go:build !darwin

package filepanel

import "unsafe"

// Install does nothing: this platform's webview opens its own file chooser.
func Install(window unsafe.Pointer) {}
