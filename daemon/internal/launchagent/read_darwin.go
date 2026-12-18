// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package launchagent

import "os/exec"

func init() {
	readPlistXML = func(path string) ([]byte, error) {
		return exec.Command("/usr/bin/plutil", "-convert", "xml1", "-o", "-", path).Output()
	}
}
