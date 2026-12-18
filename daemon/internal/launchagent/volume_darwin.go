// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package launchagent

import (
	"path/filepath"
	"syscall"
)

// mntReadOnly is MNT_RDONLY from <sys/mount.h>.
const mntReadOnly = 0x1

// readOnlyVolume reports whether path, or the nearest folder of it that
// exists, is on a read-only volume such as a mounted disk image.
func readOnlyVolume(path string) bool {
	for dir := path; ; dir = filepath.Dir(dir) {
		var stat syscall.Statfs_t
		if err := syscall.Statfs(dir, &stat); err == nil {
			return stat.Flags&mntReadOnly != 0
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}
