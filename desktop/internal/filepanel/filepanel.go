// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

// Package filepanel lets a file input in the desktop window open the system's
// file chooser.
//
// On macOS a WKWebView opens one only through its UI delegate, which it holds
// weakly. webview_go creates that delegate autoreleased and keeps no reference
// to it, so it is gone once the window is up and a click on a file input does
// nothing. Install gives the webview a delegate that stays. WebKitGTK opens
// its own chooser, so elsewhere Install does nothing.
//
// webview fixed this in its 0.12.0 release. Once webview_go vendors that,
// remove this package (https://github.com/eclipse-enclave/homeshell/issues/48).
package filepanel
