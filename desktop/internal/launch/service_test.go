// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package launch

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// scriptedRunner answers each homeshell invocation, keyed by its joined
// arguments, and records them.
type scriptedRunner struct {
	answers map[string]string
	fail    map[string]error
	calls   []string
	// gate, when set, holds every invocation up until it closes.
	gate chan struct{}
	mu   sync.Mutex
}

func (r *scriptedRunner) Run(args ...string) ([]byte, error) {
	call := strings.Join(args, " ")
	r.mu.Lock()
	gate := r.gate
	r.mu.Unlock()
	if gate != nil {
		<-gate
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call)
	if err := r.fail[call]; err != nil {
		return nil, err
	}
	return []byte(r.answers[call]), nil
}

func (r *scriptedRunner) ran(call string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Contains(r.calls, call)
}

// count is how many invocations so far contain call.
func (r *scriptedRunner) count(call string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Count(strings.Join(r.calls, "\n"), call)
}

func (r *scriptedRunner) answer(call, answer string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.answers[call] = answer
}

func (r *scriptedRunner) holdUp(gate chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gate = gate
}

const (
	statusCall = "service status --json"
	ensureCall = "ensure-running --json"
)

func statusRunner(status string) *scriptedRunner {
	return &scriptedRunner{answers: map[string]string{
		statusCall: status,
		ensureCall: `{"url":"http://127.0.0.1:8420/","spawned":true}`,
	}}
}

const (
	notInstalled    = `{"installed":false,"loaded":false,"running":false,"binaryExists":false}`
	installedHere   = `{"installed":true,"loaded":true,"running":true,"pid":7,"binary":"/Applications/HomeShell.app/Contents/MacOS/homeshell","binaryExists":true}`
	installedMoved  = `{"installed":true,"loaded":true,"running":false,"binary":"/Volumes/Old/HomeShell.app/Contents/MacOS/homeshell","binaryExists":false}`
	installedForDir = `{"installed":true,"loaded":true,"running":false,"binary":"/usr/local/bin/homeshell","binaryExists":true,"homeDir":"/x"}`
)

type fakeUI struct {
	asked, answer, askCalled bool
	marked                   bool
	shown                    error
}

func (u *fakeUI) Asked() bool { return u.asked }
func (u *fakeUI) MarkAsked()  { u.marked = true }
func (u *fakeUI) Ask() bool {
	u.askCalled = true
	return u.answer
}
func (u *fakeUI) ShowError(err error) { u.shown = err }

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func TestDefaultDaemon(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"nothing set", nil, true},
		{"empty data directory", map[string]string{"HOMESHELL_HOME_DIR": ""}, true},
		{"a data directory", map[string]string{"HOMESHELL_HOME_DIR": "/x"}, false},
		{"an address", map[string]string{"HOMESHELL_ADDR": "127.0.0.1:9"}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := DefaultDaemon(env(tt.env)); got != tt.want {
				t.Errorf("DefaultDaemon = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestPrepareServiceAsksOnce(t *testing.T) {
	runner := statusRunner(notInstalled)
	serviceUI := &fakeUI{answer: true}
	PrepareService(runner, env(nil), serviceUI)
	if !serviceUI.askCalled || !serviceUI.marked {
		t.Errorf("asked %t, marked %t; want both", serviceUI.askCalled, serviceUI.marked)
	}
	if !runner.ran("service install") {
		t.Errorf("calls = %q, want a service install", runner.calls)
	}
}

func TestPrepareServiceDeclined(t *testing.T) {
	runner := statusRunner(notInstalled)
	serviceUI := &fakeUI{answer: false}
	PrepareService(runner, env(nil), serviceUI)
	if !serviceUI.marked {
		t.Error("declining did not record that the question was asked")
	}
	if runner.ran("service install") {
		t.Errorf("calls = %q, want no install after declining", runner.calls)
	}
}

func TestPrepareServiceDoesNotAskAgain(t *testing.T) {
	runner := statusRunner(notInstalled)
	serviceUI := &fakeUI{asked: true, answer: true}
	PrepareService(runner, env(nil), serviceUI)
	if serviceUI.askCalled || runner.ran("service install") {
		t.Errorf("asked %t, calls %q; want neither", serviceUI.askCalled, runner.calls)
	}
}

func TestPrepareServiceRepairsAMovedApp(t *testing.T) {
	runner := statusRunner(installedMoved)
	serviceUI := &fakeUI{asked: true}
	PrepareService(runner, env(nil), serviceUI)
	if !runner.ran("service install") {
		t.Errorf("calls = %q, want a service install", runner.calls)
	}
	if serviceUI.askCalled {
		t.Error("asked before repairing an agent the user already chose")
	}
}

func TestPrepareServiceLeavesAnotherBinaryAlone(t *testing.T) {
	runner := statusRunner(installedHere)
	serviceUI := &fakeUI{}
	PrepareService(runner, env(nil), serviceUI)
	if runner.ran("service install") || serviceUI.askCalled {
		t.Errorf("calls %q, asked %t; want neither", runner.calls, serviceUI.askCalled)
	}
}

func TestPrepareServiceSkipsOtherDaemons(t *testing.T) {
	runner := statusRunner(notInstalled)
	serviceUI := &fakeUI{answer: true}
	PrepareService(runner, env(map[string]string{"HOMESHELL_HOME_DIR": "/x"}), serviceUI)
	if len(runner.calls) != 0 || serviceUI.askCalled {
		t.Errorf("calls %q, asked %t; want neither", runner.calls, serviceUI.askCalled)
	}
}

func TestPrepareServiceShowsAnInstallFailure(t *testing.T) {
	runner := statusRunner(notInstalled)
	runner.fail = map[string]error{"service install": errors.New("move it to Applications first")}
	serviceUI := &fakeUI{answer: true}
	PrepareService(runner, env(nil), serviceUI)
	if serviceUI.shown == nil || !strings.Contains(serviceUI.shown.Error(), "move it to Applications first") {
		t.Errorf("shown = %v, want the install failure", serviceUI.shown)
	}
}

func TestServiceMenuState(t *testing.T) {
	for _, tt := range []struct {
		name   string
		env    map[string]string
		status string
		fail   bool
		want   MenuState
	}{
		{"another daemon", map[string]string{"HOMESHELL_HOME_DIR": "/x"}, installedHere, false, MenuDisabled},
		{"installed for this app", nil, installedHere, false, MenuOn},
		{"installed for another data directory", nil, installedForDir, false, MenuOff},
		{"not installed", nil, notInstalled, false, MenuOff},
		{"status fails", nil, "", true, MenuDisabled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runner := statusRunner(tt.status)
			if tt.fail {
				runner.fail = map[string]error{statusCall: errors.New("not supported")}
			}
			if got := ServiceMenuState(runner, env(tt.env)); got != tt.want {
				t.Errorf("ServiceMenuState = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestToggleService(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status string
		want   []string
	}{
		{"on turns it off", installedHere, []string{statusCall, "service remove", ensureCall}},
		{"off turns it on", notInstalled, []string{statusCall, "service install", ensureCall}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			runner := statusRunner(tt.status)
			url, err := ToggleService(runner, env(nil))
			if err != nil {
				t.Fatal(err)
			}
			if url != "http://127.0.0.1:8420/" {
				t.Errorf("url = %q", url)
			}
			if !slices.Equal(runner.calls, tt.want) {
				t.Errorf("calls = %q, want %q", runner.calls, tt.want)
			}
		})
	}
}

func TestToggleServiceStillResolvesAfterAFailure(t *testing.T) {
	runner := statusRunner(notInstalled)
	runner.fail = map[string]error{"service install": errors.New("the daemon did not become ready")}
	url, err := ToggleService(runner, env(nil))
	if err == nil || !strings.Contains(err.Error(), "the daemon did not become ready") {
		t.Errorf("err = %v, want the install failure", err)
	}
	if url != "http://127.0.0.1:8420/" || !runner.ran(ensureCall) {
		t.Errorf("url %q, calls %q; want the window reloaded from a daemon", url, runner.calls)
	}
}

func TestServiceMenuIsDisabledUntilReady(t *testing.T) {
	menu := NewServiceMenu(statusRunner(installedHere), env(nil))
	if got := menu.State(); got != MenuDisabled {
		t.Errorf("State before Ready = %v, want MenuDisabled", got)
	}
	menu.Ready()
	waitFor(t, func() bool { return menu.State() != MenuDisabled })
	if got := menu.State(); got != MenuOn {
		t.Errorf("State after Ready = %v, want MenuOn", got)
	}
}

// The app calls Ready on its way to showing the daemon's page.
func TestServiceMenuReadyDoesNotWaitForTheStatus(t *testing.T) {
	runner := statusRunner(installedHere)
	gate := make(chan struct{})
	runner.holdUp(gate)
	menu := NewServiceMenu(runner, env(nil))

	returned := make(chan struct{})
	go func() {
		menu.Ready()
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(2 * time.Second):
		close(gate)
		t.Fatal("Ready waited for the agent's status")
	}
	if got := menu.State(); got != MenuDisabled {
		t.Errorf("State before the status is read = %v, want MenuDisabled", got)
	}
	close(gate)
	waitFor(t, func() bool { return menu.State() == MenuOn })
}

func TestServiceMenuTogglesOneAtATime(t *testing.T) {
	runner := statusRunner(notInstalled)
	menu := readyMenu(t, runner)
	release := make(chan struct{})
	done := make(chan string, 2)
	if !menu.Toggle(func(url string, err error) {
		<-release
		done <- url
	}) {
		t.Fatal("the first Toggle did not start")
	}
	if menu.Toggle(func(string, error) { done <- "second" }) {
		t.Error("a second Toggle started while the first was under way")
	}
	if got := menu.State(); got != MenuDisabled {
		t.Errorf("State during a toggle = %v, want MenuDisabled", got)
	}
	close(release)
	if url := <-done; url != "http://127.0.0.1:8420/" {
		t.Errorf("done got %q", url)
	}
	waitFor(t, func() bool { return menu.State() != MenuDisabled })
	if count := runner.count("service install"); count != 1 {
		t.Errorf("service install ran %d times, want 1", count)
	}
}

// The menu asks for the state on the main thread each time it opens, and
// reading the agent's status takes several processes.
func TestServiceMenuStateDoesNotWaitForTheStatus(t *testing.T) {
	runner := statusRunner(installedHere)
	menu := readyMenu(t, runner)
	gate := make(chan struct{})
	defer close(gate)
	runner.holdUp(gate)

	answered := make(chan MenuState, 1)
	go func() { answered <- menu.State() }()
	select {
	case got := <-answered:
		if got != MenuOn {
			t.Errorf("State = %v, want MenuOn as last read", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("State waited for the agent's status")
	}
}

func TestServiceMenuShowsAChangeMadeOutsideTheApp(t *testing.T) {
	runner := statusRunner(installedHere)
	menu := readyMenu(t, runner)
	if got := menu.State(); got != MenuOn {
		t.Fatalf("State = %v, want MenuOn", got)
	}
	runner.answer(statusCall, notInstalled)
	waitFor(t, func() bool { return menu.State() == MenuOff })
}

func TestServiceMenuShowsTheStateATogglePutItIn(t *testing.T) {
	runner := statusRunner(notInstalled)
	menu := readyMenu(t, runner)
	toggled := make(chan struct{})
	if !menu.Toggle(func(string, error) {
		runner.answer(statusCall, installedHere)
		close(toggled)
	}) {
		t.Fatal("Toggle did not start")
	}
	<-toggled
	waitFor(t, func() bool { return menu.State() != MenuDisabled })
	if got := menu.State(); got != MenuOn {
		t.Errorf("State after the toggle = %v, want MenuOn", got)
	}
}

// readyMenu is a menu over runner whose first read of the status is done.
func readyMenu(t *testing.T, runner *scriptedRunner) *ServiceMenu {
	t.Helper()
	menu := NewServiceMenu(runner, env(nil))
	menu.Ready()
	waitFor(t, func() bool { return menu.State() != MenuDisabled })
	return menu
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
