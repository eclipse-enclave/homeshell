// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

//go:build darwin

package notification

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework UserNotifications
#include <stdlib.h>
#include "notification_darwin.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

// Post shows the notification as the app whose bundle this executable is in,
// asking the user's permission the first time. It returns once the system has
// taken the notification, ErrNotAllowed when the user has turned the app's
// notifications off, and another error when it cannot post at all, as outside
// a bundle.
func Post(notification Notification) error {
	title := C.CString(notification.Title)
	defer C.free(unsafe.Pointer(title))
	body := C.CString(notification.Body)
	defer C.free(unsafe.Pointer(body))
	sound := C.CString(notification.Sound)
	defer C.free(unsafe.Pointer(sound))

	about := C.CString(encodeTarget(notification.Target))
	defer C.free(unsafe.Pointer(about))
	identifier := C.CString(identifierFor(notification.Target))
	defer C.free(unsafe.Pointer(identifier))

	var message *C.char
	switch C.notificationPost(title, body, sound, about, identifier, &message) {
	case C.notificationPosted:
		return nil
	case C.notificationNotAllowed:
		return ErrNotAllowed
	default:
		defer C.free(unsafe.Pointer(message))
		return errors.New(C.GoString(message))
	}
}

// responder is what Install was given. It is set once, before the notification
// center can call notificationResponded.
var responder func(Target, Action)

// Install makes the running app the one that answers for its notifications: it
// shows them while it is the frontmost app too, when macOS would otherwise only
// list them, and calls respond when the user clicks one that is about a
// session, or its button. respond may run on any thread and must not block.
// Install must run on the main thread once NSApp exists.
func Install(respond func(Target, Action)) {
	responder = respond
	C.notificationInstall()
}

//export notificationResponded
func notificationResponded(about *C.char, action C.int) {
	target, ok := decodeTarget(C.GoString(about))
	if !ok || responder == nil {
		return
	}
	if action == C.notificationActionTerminal {
		responder(target, ActionTerminal)
		return
	}
	responder(target, ActionShow)
}

// BringForward makes the app the frontmost one, as a click on one of its
// notifications does. Main thread only.
func BringForward() {
	C.notificationBringForward()
}

// Withdraw removes the app's delivered notifications about target's session. It
// needs no permission to notify, and fails outside an app bundle.
func Withdraw(target Target) error {
	prefix := C.CString(sessionPrefix(target))
	defer C.free(unsafe.Pointer(prefix))
	var message *C.char
	if C.notificationWithdraw(prefix, &message) != C.notificationPosted {
		defer C.free(unsafe.Pointer(message))
		return errors.New(C.GoString(message))
	}
	return nil
}
