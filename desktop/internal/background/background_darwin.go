// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package background

/*
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#include "background_darwin.h"
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"
)

// Asked reports whether the user has been asked before.
func (p Prefs) Asked() bool {
	suite, key := C.CString(p.Suite), C.CString(askedKey)
	defer C.free(unsafe.Pointer(suite))
	defer C.free(unsafe.Pointer(key))
	return bool(C.backgroundGetBool(suite, key))
}

// MarkAsked records that the user has been asked.
func (p Prefs) MarkAsked() {
	suite, key := C.CString(p.Suite), C.CString(askedKey)
	defer C.free(unsafe.Pointer(suite))
	defer C.free(unsafe.Pointer(key))
	C.backgroundSetBool(suite, key, true)
}

// forget removes a test suite's defaults.
func (p Prefs) forget() {
	suite := C.CString(p.Suite)
	defer C.free(unsafe.Pointer(suite))
	C.backgroundForget(suite)
}

// AskInSheet shows the question as a sheet on window, an NSWindow, and hands
// whether the user accepted to answer. It returns at once, leaving the window
// free to draw; call it on the main thread, where answer later runs.
func AskInSheet(window unsafe.Pointer, answer func(accepted bool)) {
	C.backgroundAskInSheet(window, C.uintptr_t(cgo.NewHandle(answer)))
}

//export goBackgroundAnswered
func goBackgroundAnswered(handle C.uintptr_t, accepted C.bool) {
	answerHandle := cgo.Handle(handle)
	answer := answerHandle.Value().(func(bool))
	answerHandle.Delete()
	answer(bool(accepted))
}

// ShowError shows err in an alert, on the main thread.
func ShowError(err error) {
	message := C.CString(err.Error())
	defer C.free(unsafe.Pointer(message))
	C.backgroundShowError(message)
}

// newTestWindow, closeTestWindow, attachedSheetText and endSheetWith let tests
// drive a sheet as the user would.
func newTestWindow() unsafe.Pointer { return C.backgroundNewTestWindow() }

func closeTestWindow(window unsafe.Pointer) { C.backgroundCloseTestWindow(window) }

func attachedSheetText(window unsafe.Pointer) string {
	text := C.backgroundAttachedSheetText(window)
	defer C.free(unsafe.Pointer(text))
	return C.GoString(text)
}

func endSheetWith(window unsafe.Pointer, button string) {
	title := C.CString(button)
	defer C.free(unsafe.Pointer(title))
	C.backgroundEndSheetWith(window, title)
}
