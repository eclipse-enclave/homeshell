// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package launchagent

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRenderRoundTrips(t *testing.T) {
	bin := "/Applications/HomeShell.app/Contents/MacOS/homeshell"
	cases := []struct {
		name string
		spec Spec
	}{
		{"no flags", Spec{Binary: bin, LogPath: "/Users/x/Library/Application Support/homeshell/daemon.log",
			Env: map[string]string{"GOTRACEBACK": "crash"}}},
		{"home dir only", Spec{Binary: bin, HomeDir: "/Users/x/hs", LogPath: "/Users/x/hs/daemon.log",
			Env: map[string]string{"GOTRACEBACK": "crash"}}},
		{"both flags", Spec{Binary: bin, HomeDir: "/Users/x/hs", Addr: "127.0.0.1:9999",
			LogPath: "/Users/x/hs/daemon.log", Env: map[string]string{"GOTRACEBACK": "crash", "FOO": "bar"}}},
		{"special characters", Spec{Binary: "/Users/x/Apps & Tools/HomeShell.app/Contents/MacOS/homeshell",
			HomeDir: "/Users/x/<odd> \"dir\"", LogPath: "/Users/x/<odd> \"dir\"/daemon.log",
			Env: map[string]string{"GOTRACEBACK": "crash"}}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(Render(tt.spec))
			if err != nil {
				t.Fatalf("Parse(Render()) error: %v\n%s", err, Render(tt.spec))
			}
			if !reflect.DeepEqual(got, tt.spec) {
				t.Errorf("round trip = %+v, want %+v", got, tt.spec)
			}
		})
	}
}

func TestRenderSetsTheLaunchdKeys(t *testing.T) {
	spec := Spec{Binary: "/bin/homeshell", HomeDir: "/d", Addr: "127.0.0.1:1",
		LogPath: "/d/daemon.log", Env: map[string]string{"GOTRACEBACK": "crash"}}
	root, err := decodePlist(Render(spec))
	if err != nil {
		t.Fatalf("decoding: %v", err)
	}
	dict, ok := root.(map[string]any)
	if !ok {
		t.Fatalf("root is %T, want a dict", root)
	}
	want := map[string]any{
		"Label":                "org.eclipse.homeshell.daemon",
		"ProgramArguments":     []any{"/bin/homeshell", "serve", "-home-dir", "/d", "-addr", "127.0.0.1:1"},
		"RunAtLoad":            false,
		"KeepAlive":            map[string]any{"Crashed": true},
		"AbandonProcessGroup":  true,
		"StandardOutPath":      "/d/daemon.log",
		"StandardErrorPath":    "/d/daemon.log",
		"EnvironmentVariables": map[string]any{"GOTRACEBACK": "crash"},
	}
	if !reflect.DeepEqual(dict, want) {
		t.Errorf("plist =\n%#v\nwant\n%#v", dict, want)
	}
}

func TestParseIgnoresUnknownKeys(t *testing.T) {
	plist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AbandonProcessGroup</key>
	<true/>
	<key>EnvironmentVariables</key>
	<dict>
		<key>GOTRACEBACK</key>
		<string>crash</string>
	</dict>
	<key>KeepAlive</key>
	<dict>
		<key>Crashed</key>
		<true/>
	</dict>
	<key>Label</key>
	<string>org.eclipse.homeshell.daemon</string>
	<key>Nice</key>
	<integer>5</integer>
	<key>ProcessType</key>
	<string>Interactive</string>
	<key>ProgramArguments</key>
	<array>
		<string>/bin/homeshell</string>
		<string>serve</string>
	</array>
	<key>RunAtLoad</key>
	<false/>
	<key>StandardErrorPath</key>
	<string>/d/daemon.log</string>
	<key>StandardOutPath</key>
	<string>/d/daemon.log</string>
	<key>WatchPaths</key>
	<array>
		<dict><key>x</key><real>1.5</real></dict>
	</array>
</dict>
</plist>
`
	got, err := Parse([]byte(plist))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	want := Spec{Binary: "/bin/homeshell", LogPath: "/d/daemon.log", Env: map[string]string{"GOTRACEBACK": "crash"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Parse = %+v, want %+v", got, want)
	}
}

func TestParseRejectsAPlistThatIsNotTheAgent(t *testing.T) {
	for _, plist := range []string{
		`<plist version="1.0"><array/></plist>`,
		`<plist version="1.0"><dict><key>Label</key><string>x</string></dict></plist>`,
		`not xml at all`,
	} {
		if _, err := Parse([]byte(plist)); err == nil {
			t.Errorf("Parse(%q) succeeded, want an error", plist)
		}
	}
}

func TestParsePrint(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want Job
	}{
		{"running", "gui/501/org.eclipse.homeshell.daemon = {\n\tactive count = 1\n\tstate = running\n\n\tprogram = /bin/homeshell\n\tpid = 4242\n}\n",
			Job{Loaded: true, Running: true, PID: 4242}},
		{"not running", "gui/501/org.eclipse.homeshell.daemon = {\n\tstate = not running\n\truns = 1\n\tlast exit code = 78: EX_CONFIG\n}\n",
			Job{Loaded: true, LastExit: "78: EX_CONFIG"}},
		{"nested pid ignored", "x = {\n\tstate = not running\n\tendpoints = {\n\t\tpid = 7\n\t}\n}\n",
			Job{Loaded: true}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if got := parsePrint(tt.out); got != tt.want {
				t.Errorf("parsePrint = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestUnsuitable(t *testing.T) {
	translocated := "/private/var/folders/x/T/AppTranslocation/ABC/d/HomeShell.app/Contents/MacOS/homeshell"
	err := Unsuitable(translocated)
	if err == nil || !strings.Contains(err.Error(), "Applications") {
		t.Errorf("Unsuitable(translocated) = %v, want an error mentioning Applications", err)
	}
	if err := Unsuitable(filepath.Join(t.TempDir(), "homeshell")); err != nil {
		t.Errorf("Unsuitable(temp dir) = %v, want nil", err)
	}
}

func TestDefaultPath(t *testing.T) {
	t.Setenv("HOME", "/Users/x")
	got, err := DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := "/Users/x/Library/LaunchAgents/org.eclipse.homeshell.daemon.plist"; got != want {
		t.Errorf("DefaultPath = %q, want %q", got, want)
	}
}

func TestSpecDataDir(t *testing.T) {
	t.Setenv("HOME", "/Users/x")
	for _, tt := range []struct {
		name string
		spec Spec
		want string
	}{
		{"default", Spec{}, "/Users/x/Library/Application Support/homeshell"},
		{"XDG_DATA_HOME in its environment", Spec{Env: map[string]string{"XDG_DATA_HOME": "/xdg"}}, "/xdg/homeshell"},
		{"home dir wins", Spec{HomeDir: "/d/", Env: map[string]string{"XDG_DATA_HOME": "/xdg"}}, "/d"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.spec.DataDir()
			if err != nil || got != tt.want {
				t.Errorf("DataDir = (%q, %v), want %q", got, err, tt.want)
			}
		})
	}
}
