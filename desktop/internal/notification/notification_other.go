// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

//go:build !darwin

package notification

import "errors"

// Post fails outside macOS, where the daemon posts notifications itself.
func Post(Notification) error {
	return errors.New("posting as the app is for macOS only")
}

// Install does nothing outside macOS.
func Install(respond func(Target, Action)) {}

// BringForward does nothing outside macOS.
func BringForward() {}

// Withdraw does nothing off macOS, where nothing is posted.
func Withdraw(Target) error { return nil }
