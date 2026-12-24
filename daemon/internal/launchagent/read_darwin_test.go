// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package launchagent

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// LaunchControl, like Xcode, may save a plist in binary form.
func TestReadFileReadsABinaryPlist(t *testing.T) {
	spec := Spec{Binary: "/Applications/HomeShell.app/Contents/MacOS/homeshell", LogPath: "/d/daemon.log",
		Env: map[string]string{"GOTRACEBACK": "crash", "FOO": "bar"}}
	path := filepath.Join(t.TempDir(), Label+".plist")
	if err := os.WriteFile(path, Render(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/plutil", "-convert", "binary1", path).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v: %s", err, out)
	}
	got, err := ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !reflect.DeepEqual(got, spec) {
		t.Errorf("ReadFile = %+v, want %+v", got, spec)
	}
}
