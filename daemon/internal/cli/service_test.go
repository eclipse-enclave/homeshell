// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eclipsesource/homeshell/daemon/internal/daemonstate"
	"github.com/eclipsesource/homeshell/daemon/internal/launchagent"
	"github.com/eclipsesource/homeshell/daemon/internal/persist"
)

// fakeLaunchctl records the launchctl verbs it is asked to run.
type fakeLaunchctl struct {
	job          launchagent.Job
	bootstrapErr error
	kickstartErr error
	// exitOnStart makes a kickstarted daemon exit at once, as when launchd
	// cannot run it.
	exitOnStart bool
	calls       []string
	mu          sync.Mutex
}

func (fixture *fakeLaunchctl) Print() (launchagent.Job, error) {
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	return fixture.job, nil
}

func (fixture *fakeLaunchctl) Bootstrap(path string) error {
	fixture.calls = append(fixture.calls, "bootstrap "+path)
	if fixture.bootstrapErr == nil {
		fixture.job.Loaded = true
	}
	return fixture.bootstrapErr
}

func (fixture *fakeLaunchctl) Bootout() error {
	fixture.calls = append(fixture.calls, "bootout")
	fixture.job = launchagent.Job{}
	return nil
}

func (fixture *fakeLaunchctl) Kickstart() error {
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	fixture.calls = append(fixture.calls, "kickstart")
	if fixture.kickstartErr == nil && !fixture.exitOnStart {
		fixture.job.Running, fixture.job.PID = true, 4242
	}
	if fixture.exitOnStart {
		fixture.job.LastExit = "78: EX_CONFIG"
	}
	return fixture.kickstartErr
}

type serviceFixture struct {
	launchctl *fakeLaunchctl
	plist     string
	binary    string
	dataDir   string
	stopped   []int
}

// stubService points every seam of the service verb at fakes: a temporary
// plist path, a binary in a temporary folder, a fake launchctl, macOS, a
// signal that records the pid, and processes that are gone once signalled.
func stubService(t *testing.T) *serviceFixture {
	t.Helper()
	isolateStateFile(t)
	dir := t.TempDir()
	fixture := &serviceFixture{
		launchctl: &fakeLaunchctl{},
		plist:     filepath.Join(dir, "LaunchAgents", launchagent.Label+".plist"),
		binary:    filepath.Join(dir, "HomeShell.app", "Contents", "MacOS", "homeshell"),
	}
	if err := os.MkdirAll(filepath.Dir(fixture.binary), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixture.binary, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	fixture.dataDir, _ = persist.DefaultDir()

	origGOOS, origLaunchctl, origPath, origRead, origExe := serviceGOOS, newLaunchctl, agentPath, readAgent, serviceExecutable
	origSignal, origAlive, origTimeout := signalStop, processAlive, agentReadyTimeout
	t.Cleanup(func() {
		serviceGOOS, newLaunchctl, agentPath, readAgent, serviceExecutable = origGOOS, origLaunchctl, origPath, origRead, origExe
		signalStop, processAlive, agentReadyTimeout = origSignal, origAlive, origTimeout
	})
	serviceGOOS = "darwin"
	newLaunchctl = func() launchagent.Launchctl { return fixture.launchctl }
	agentPath = func() (string, error) { return fixture.plist, nil }
	readAgent = func(path string) (launchagent.Spec, error) {
		data, err := os.ReadFile(path)
		if err != nil {
			return launchagent.Spec{}, err
		}
		return launchagent.Parse(data)
	}
	serviceExecutable = func() (string, error) { return fixture.binary, nil }
	signalStop = func(pid int) error {
		fixture.launchctl.calls = append(fixture.launchctl.calls, "stop")
		fixture.stopped = append(fixture.stopped, pid)
		return nil
	}
	processAlive = func(pid int) bool {
		for _, stopped := range fixture.stopped {
			if stopped == pid {
				return false
			}
		}
		return true
	}
	agentReadyTimeout = 2 * time.Second
	return fixture
}

// stubDaemons makes discovery report each daemon in turn, the last one for
// every call after; pid 0 means none is running.
func stubDaemons(t *testing.T, pids ...int) {
	t.Helper()
	orig := discoverPhase
	t.Cleanup(func() { discoverPhase = orig })
	calls := 0
	discoverPhase = func(context.Context) (daemonstate.State, daemonPhase, error) {
		pid := pids[len(pids)-1]
		if calls < len(pids) {
			pid = pids[calls]
		}
		calls++
		if pid == 0 {
			return daemonstate.State{}, daemonNone, nil
		}
		return daemonstate.State{Address: "127.0.0.1:8420", PID: pid}, daemonRunning, nil
	}
}

func (f *serviceFixture) writeAgent(t *testing.T, spec launchagent.Spec) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.plist), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.plist, launchagent.Render(spec), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *serviceFixture) installedSpec(t *testing.T) launchagent.Spec {
	t.Helper()
	spec, err := readAgent(f.plist)
	if err != nil {
		t.Fatalf("reading the installed agent: %v", err)
	}
	return spec
}

func (f *serviceFixture) defaultSpec() launchagent.Spec {
	return launchagent.Spec{Binary: f.binary, LogPath: filepath.Join(f.dataDir, "daemon.log")}
}

func TestServiceRefusesOtherPlatforms(t *testing.T) {
	fixture := stubService(t)
	serviceGOOS = "linux"
	for _, sub := range []string{"install", "remove", "status"} {
		code, _, stderr := runVerb(runService, []string{sub})
		if code != 1 {
			t.Errorf("%s: exit code = %d, want 1", sub, code)
		}
		if want := "homeshell: homeshell service is not supported on this platform yet\n"; stderr != want {
			t.Errorf("%s: stderr = %q, want %q", sub, stderr, want)
		}
	}
	if len(fixture.launchctl.calls) != 0 {
		t.Errorf("launchctl calls = %q, want none", fixture.launchctl.calls)
	}
}

func TestServiceInstallWritesAndLoadsTheAgent(t *testing.T) {
	fixture := stubService(t)
	stubDaemons(t, 0)

	code, stdout, stderr := runVerb(runService, []string{"install"})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	info, err := os.Stat(fixture.plist)
	if err != nil {
		t.Fatalf("plist not written: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o644 {
		t.Errorf("plist mode = %o, want 644", mode)
	}
	if got, want := fixture.installedSpec(t), fixture.defaultSpec(); !reflect.DeepEqual(got, want) {
		t.Errorf("installed spec = %+v, want %+v", got, want)
	}
	if want := []string{"bootstrap " + fixture.plist}; !reflect.DeepEqual(fixture.launchctl.calls, want) {
		t.Errorf("launchctl calls = %q, want %q", fixture.launchctl.calls, want)
	}
	if !strings.Contains(stdout, fixture.plist) {
		t.Errorf("stdout = %q, want it to name the plist", stdout)
	}
}

func TestServiceInstallHandsOverARunningDaemon(t *testing.T) {
	fixture := stubService(t)
	stubDaemons(t, 100, 0, 200)

	code, stdout, stderr := runVerb(runService, []string{"install"})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if want := []string{"bootstrap " + fixture.plist, "stop", "kickstart"}; !reflect.DeepEqual(fixture.launchctl.calls, want) {
		t.Errorf("launchctl calls = %q, want %q", fixture.launchctl.calls, want)
	}
	if !reflect.DeepEqual(fixture.stopped, []int{100}) {
		t.Errorf("stopped = %v, want [100]", fixture.stopped)
	}
	if !strings.Contains(stdout, "pid 100") {
		t.Errorf("stdout = %q, want it to name the daemon handed over", stdout)
	}
}

func TestServiceInstallTwiceChangesNothing(t *testing.T) {
	fixture := stubService(t)
	fixture.writeAgent(t, fixture.defaultSpec())
	fixture.launchctl.job = launchagent.Job{Loaded: true, Running: true, PID: 100}
	stubDaemons(t, 100)

	code, stdout, stderr := runVerb(runService, []string{"install"})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if len(fixture.launchctl.calls) != 0 {
		t.Errorf("launchctl calls = %q, want none", fixture.launchctl.calls)
	}
	if !strings.Contains(stdout, "already installed") {
		t.Errorf("stdout = %q, want it to say the agent is already installed", stdout)
	}
}

func TestServiceInstallReplacesAMovedBinary(t *testing.T) {
	fixture := stubService(t)
	old := fixture.defaultSpec()
	old.Binary = "/Volumes/Old/HomeShell.app/Contents/MacOS/homeshell"
	old.Env = map[string]string{"FOO": "bar"}
	fixture.writeAgent(t, old)
	fixture.launchctl.job = launchagent.Job{Loaded: true, Running: true, PID: 100}
	fixture.stopped = []int{100} // bootout stops the old daemon
	stubDaemons(t, 0, 200)

	code, _, stderr := runVerb(runService, []string{"install"})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if want := []string{"bootout", "bootstrap " + fixture.plist, "kickstart"}; !reflect.DeepEqual(fixture.launchctl.calls, want) {
		t.Errorf("launchctl calls = %q, want %q", fixture.launchctl.calls, want)
	}
	got := fixture.installedSpec(t)
	if got.Binary != fixture.binary {
		t.Errorf("binary = %q, want %q", got.Binary, fixture.binary)
	}
	if want := map[string]string{"FOO": "bar"}; !reflect.DeepEqual(got.Env, want) {
		t.Errorf("env = %v, want %v", got.Env, want)
	}
}

func TestServiceInstallRefusesATranslocatedApp(t *testing.T) {
	fixture := stubService(t)
	stubDaemons(t, 0)
	serviceExecutable = func() (string, error) {
		return "/private/var/folders/x/T/AppTranslocation/ABC/d/HomeShell.app/Contents/MacOS/homeshell", nil
	}

	code, _, stderr := runVerb(runService, []string{"install"})
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stderr, "Applications") {
		t.Errorf("stderr = %q, want it to say to move HomeShell to Applications", stderr)
	}
	if _, err := os.Stat(fixture.plist); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("plist written for a translocated app: %v", err)
	}
	if len(fixture.launchctl.calls) != 0 {
		t.Errorf("launchctl calls = %q, want none", fixture.launchctl.calls)
	}
}

func TestServiceInstallRecordsItsFlags(t *testing.T) {
	fixture := stubService(t)
	stubDaemons(t, 0)
	dataDir := t.TempDir()

	code, _, stderr := runVerb(runService, []string{"install", "--home-dir", dataDir, "--addr", "127.0.0.1:9999"})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	got := fixture.installedSpec(t)
	if got.HomeDir != dataDir || got.Addr != "127.0.0.1:9999" {
		t.Errorf("flags = (%q, %q), want (%q, 127.0.0.1:9999)", got.HomeDir, got.Addr, dataDir)
	}
	if want := filepath.Join(dataDir, "daemon.log"); got.LogPath != want {
		t.Errorf("log = %q, want %q", got.LogPath, want)
	}
}

// launchd runs the agent from the root folder, where a relative path names
// another place than it did for whoever installed the agent.
func TestServiceInstallMakesTheDataDirectoryAbsolute(t *testing.T) {
	fixture := stubService(t)
	stubDaemons(t, 0)
	workDir := t.TempDir()
	t.Chdir(workDir)

	code, _, stderr := runVerb(runService, []string{"install", "--home-dir", "data"})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	got := fixture.installedSpec(t)
	want := filepath.Join(workDir, "data")
	if got.HomeDir != want {
		t.Errorf("data directory = %q, want %q", got.HomeDir, want)
	}
	if wantLog := filepath.Join(want, "daemon.log"); got.LogPath != wantLog {
		t.Errorf("log = %q, want %q", got.LogPath, wantLog)
	}
}

func TestServiceRemoveUnloadsAndDeletes(t *testing.T) {
	fixture := stubService(t)
	fixture.writeAgent(t, fixture.defaultSpec())
	fixture.launchctl.job = launchagent.Job{Loaded: true, Running: true, PID: 100}
	fixture.stopped = []int{100}

	code, stdout, stderr := runVerb(runService, []string{"remove"})
	if code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if want := []string{"bootout"}; !reflect.DeepEqual(fixture.launchctl.calls, want) {
		t.Errorf("launchctl calls = %q, want %q", fixture.launchctl.calls, want)
	}
	if _, err := os.Stat(fixture.plist); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("plist still present: %v", err)
	}
	if !strings.Contains(stdout, "stopped daemon (pid 100)") {
		t.Errorf("stdout = %q, want it to name the stopped daemon", stdout)
	}
}

func TestServiceRemoveWhenNothingIsInstalled(t *testing.T) {
	fixture := stubService(t)

	code, stdout, _ := runVerb(runService, []string{"remove"})
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "no launch agent is installed\n" {
		t.Errorf("stdout = %q", stdout)
	}
	if len(fixture.launchctl.calls) != 0 {
		t.Errorf("launchctl calls = %q, want none", fixture.launchctl.calls)
	}
}

func TestServiceStatusJSON(t *testing.T) {
	t.Run("nothing installed", func(t *testing.T) {
		stubService(t)
		code, stdout, _ := runVerb(runService, []string{"status", "--json"})
		if code != 0 {
			t.Errorf("exit code = %d, want 0", code)
		}
		want := `{"installed":false,"loaded":false,"running":false,"binaryExists":false}`
		if strings.TrimSpace(stdout) != want {
			t.Errorf("stdout = %s, want %s", stdout, want)
		}
	})
	t.Run("installed and running", func(t *testing.T) {
		fixture := stubService(t)
		spec := fixture.defaultSpec()
		spec.HomeDir, spec.Addr = "/d", "127.0.0.1:1"
		fixture.writeAgent(t, spec)
		fixture.launchctl.job = launchagent.Job{Loaded: true, Running: true, PID: 100}
		_, stdout, _ := runVerb(runService, []string{"status", "--json"})
		var got serviceStatus
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("stdout %q: %v", stdout, err)
		}
		want := serviceStatus{Installed: true, Loaded: true, Running: true, PID: 100, Binary: fixture.binary,
			BinaryExists: true, HomeDir: "/d", Addr: "127.0.0.1:1"}
		if got != want {
			t.Errorf("status = %+v, want %+v", got, want)
		}
	})
}

func TestServiceInstallRecordsXDGDataHome(t *testing.T) {
	fixture := stubService(t)
	stubDaemons(t, 0)
	t.Setenv("XDG_DATA_HOME", "/xdg")

	if code, _, stderr := runVerb(runService, []string{"install"}); code != 0 {
		t.Fatalf("exit code = %d, stderr %q", code, stderr)
	}
	if got := fixture.installedSpec(t).Env["XDG_DATA_HOME"]; got != "/xdg" {
		t.Errorf("XDG_DATA_HOME in the agent = %q, want /xdg", got)
	}
}
