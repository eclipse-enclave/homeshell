// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

//go:build !darwin

package background

import (
	"log"
	"unsafe"
)

// Asked is always true off macOS, so the question is never asked.
func (Prefs) Asked() bool { return true }

func (Prefs) MarkAsked() {}

func AskInSheet(_ unsafe.Pointer, answer func(accepted bool)) { answer(false) }

func ShowError(err error) { log.Printf("homeshell-desktop: %v", err) }
