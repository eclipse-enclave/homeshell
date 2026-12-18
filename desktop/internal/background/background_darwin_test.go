// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package background

import (
	"os"
	"runtime"
	"strconv"
	"testing"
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

func TestPrefsRemembersTheQuestion(t *testing.T) {
	prefs := Prefs{Suite: "org.eclipse.homeshell.test." + strconv.Itoa(os.Getpid())}
	t.Cleanup(prefs.forget)
	if prefs.Asked() {
		t.Fatal("Asked() = true before the question was asked")
	}
	prefs.MarkAsked()
	if !prefs.Asked() {
		t.Error("Asked() = false after MarkAsked")
	}
}

func TestAskInSheetAttachesTheQuestionToTheWindow(t *testing.T) {
	for _, tt := range []struct {
		button string
		want   bool
	}{
		{"Use a Launch Agent", true},
		{"Not Now", false},
	} {
		t.Run(tt.button, func(t *testing.T) {
			answers := make(chan bool, 1)
			var sheet string
			onMain(func() {
				window := newTestWindow()
				defer closeTestWindow(window)
				AskInSheet(window, func(accepted bool) { answers <- accepted })
				sheet = attachedSheetText(window)
				endSheetWith(window, tt.button)
			})
			if sheet != "Keep HomeShell running in the background?" {
				t.Errorf("the window's sheet says %q, want the question", sheet)
			}
			select {
			case got := <-answers:
				if got != tt.want {
					t.Errorf("answer after %s = %t, want %t", tt.button, got, tt.want)
				}
			default:
				t.Errorf("no answer after %s", tt.button)
			}
		})
	}
}
