// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

//go:build darwin

package filepanel

import (
	"os"
	"runtime"
	"testing"

	webview "github.com/webview/webview_go"
)

// AppKit objects belong to the main thread, but tests run on other goroutines,
// so TestMain keeps the main thread and runs each AppKit call there.
var onMainThread = make(chan func())

func init() {
	runtime.LockOSThread()
}

func TestMain(m *testing.M) {
	exitCode := make(chan int)
	go func() {
		exitCode <- m.Run()
	}()
	for {
		select {
		case work := <-onMainThread:
			work()
		case code := <-exitCode:
			os.Exit(code)
		}
	}
}

func onMain(work func()) {
	done := make(chan struct{})
	onMainThread <- func() {
		defer close(done)
		work()
	}
	<-done
}

func TestInstallLeavesTheWebviewADelegateThatOpensFilePanels(t *testing.T) {
	var before, after bool
	onMain(func() {
		window := webview.New(false)
		defer window.Destroy()
		before = answersOpenPanel(window.Window())
		Install(window.Window())
		drainAutoreleasePool()
		after = answersOpenPanel(window.Window())
	})
	if before {
		t.Error("webview_go keeps its own UI delegate now, so remove package filepanel: see " +
			"https://github.com/eclipse-enclave/homeshell/issues/48")
	}
	if !after {
		t.Error("after Install the webview has no UI delegate that opens file panels")
	}
}

func TestInstallIgnoresAWindowWithoutAWebview(t *testing.T) {
	onMain(func() {
		Install(newPlainWindow())
	})
}
