// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
)

// ServiceStatus mirrors the JSON printed by `homeshell service status --json`.
type ServiceStatus struct {
	Installed    bool   `json:"installed"`
	Loaded       bool   `json:"loaded"`
	Running      bool   `json:"running"`
	PID          int    `json:"pid"`
	Binary       string `json:"binary"`
	BinaryExists bool   `json:"binaryExists"`
	HomeDir      string `json:"homeDir"`
	Addr         string `json:"addr"`
}

// servesDefault reports whether the agent runs the default daemon, the one an
// app with no data directory or address in its environment uses.
func (s ServiceStatus) servesDefault() bool {
	return s.Installed && s.HomeDir == "" && s.Addr == ""
}

// QueryService reports the daemon's launch agent.
func QueryService(runner Runner) (ServiceStatus, error) {
	out, err := runner.Run("service", "status", "--json")
	if err != nil {
		return ServiceStatus{}, fmt.Errorf("reading the launch agent's status: %w", err)
	}
	var status ServiceStatus
	if err := json.Unmarshal(out, &status); err != nil {
		return ServiceStatus{}, fmt.Errorf("parsing the launch agent's status: %w", err)
	}
	return status, nil
}

// InstallService installs the launch agent for the default daemon and hands a
// running daemon over to it.
func InstallService(runner Runner) error {
	if _, err := runner.Run("service", "install"); err != nil {
		return fmt.Errorf("installing the launch agent: %w", err)
	}
	return nil
}

// RemoveService stops the launch agent's daemon and removes the agent.
func RemoveService(runner Runner) error {
	if _, err := runner.Run("service", "remove"); err != nil {
		return fmt.Errorf("removing the launch agent: %w", err)
	}
	return nil
}

// DefaultDaemon reports whether the app uses the default daemon: its
// environment names no data directory and no address. Only that daemon is
// offered a launch agent, so that a development build pointed elsewhere
// leaves the user's agent alone.
func DefaultDaemon(lookupEnv func(string) string) bool {
	return lookupEnv(homeDirEnv) == "" && lookupEnv(addrEnv) == ""
}

// ServiceUI is the native side of the launch agent question.
type ServiceUI interface {
	// Asked reports whether the user has been asked before.
	Asked() bool
	MarkAsked()
	// Ask shows the question and reports whether the user accepted.
	Ask() bool
	ShowError(err error)
}

// PrepareService runs before the app first starts a daemon. It asks once
// whether to run the daemon as a launch agent, and reinstalls an agent whose
// binary is gone, as it is when HomeShell.app has been moved. Failures leave
// the app to start a daemon directly.
func PrepareService(runner Runner, lookupEnv func(string) string, serviceUI ServiceUI) {
	if !DefaultDaemon(lookupEnv) {
		return
	}
	status, err := QueryService(runner)
	if err != nil {
		log.Printf("homeshell-desktop: %v", err)
		return
	}
	switch {
	case status.servesDefault() && !status.BinaryExists:
		if err := InstallService(runner); err != nil {
			serviceUI.ShowError(err)
		}
	case !status.Installed && !serviceUI.Asked():
		serviceUI.MarkAsked()
		if !serviceUI.Ask() {
			return
		}
		if err := InstallService(runner); err != nil {
			serviceUI.ShowError(err)
		}
	}
}

// MenuState is the state of the Run in Background menu item.
type MenuState int

const (
	MenuDisabled MenuState = iota
	MenuOff
	MenuOn
)

// ServiceMenuState is checked when the agent runs this app's daemon, and
// disabled when the app uses another daemon or the agent's status is unknown.
func ServiceMenuState(runner Runner, lookupEnv func(string) string) MenuState {
	if !DefaultDaemon(lookupEnv) {
		return MenuDisabled
	}
	status, err := QueryService(runner)
	if err != nil {
		return MenuDisabled
	}
	if status.servesDefault() {
		return MenuOn
	}
	return MenuOff
}

// ToggleService installs or removes the launch agent, as the menu item's state
// says, and returns the URL of the daemon that then serves the app. When the
// change fails it still ensures a daemon is running, since a failed install
// may already have stopped the one the app used, and returns that daemon's URL
// with the error.
func ToggleService(runner Runner, lookupEnv func(string) string) (string, error) {
	if !DefaultDaemon(lookupEnv) {
		return "", errors.New("the launch agent runs only the default daemon")
	}
	status, err := QueryService(runner)
	if err != nil {
		return "", err
	}
	if status.servesDefault() {
		err = RemoveService(runner)
	} else {
		err = InstallService(runner)
	}
	url, resolveErr := resolveURL(runner, lookupEnv)
	return url, errors.Join(err, resolveErr)
}

// ServiceMenu backs the Run in Background menu item. The item is
// disabled until Ready has read the agent's status, and while a toggle is
// under way, so that one change cannot overtake another.
type ServiceMenu struct {
	runner    Runner
	lookupEnv func(string) string
	busy      atomic.Bool
	// state is the MenuState last read from the agent's status. reading
	// serializes the reads, so that the state kept is the newest one read.
	state      atomic.Int32
	reading    sync.Mutex
	refreshing atomic.Bool
}

// NewServiceMenu returns a menu whose item is disabled until Ready.
func NewServiceMenu(runner Runner, lookupEnv func(string) string) *ServiceMenu {
	menu := &ServiceMenu{runner: runner, lookupEnv: lookupEnv}
	menu.busy.Store(true)
	return menu
}

// Ready is called once the app's first daemon is up. It reads the agent's
// status in the background and enables the item when that is known.
func (m *ServiceMenu) Ready() {
	go func() {
		m.refresh()
		m.busy.Store(false)
	}()
}

// State is the item's state: disabled while busy, else as ServiceMenuState
// last read it. The menu asks on the main thread each time it opens, and the
// agent's status takes several processes to read, so State does not wait for
// it. It starts a new read in the background, and a change made outside the
// app shows the next time the menu opens.
func (m *ServiceMenu) State() MenuState {
	if m.busy.Load() {
		return MenuDisabled
	}
	if m.refreshing.CompareAndSwap(false, true) {
		go func() {
			defer m.refreshing.Store(false)
			m.refresh()
		}()
	}
	return MenuState(m.state.Load())
}

// refresh reads the agent's status and keeps the item's state.
func (m *ServiceMenu) refresh() {
	m.reading.Lock()
	defer m.reading.Unlock()
	m.state.Store(int32(ServiceMenuState(m.runner, m.lookupEnv)))
}

// Toggle runs ToggleService in the background and hands its result to done,
// unless a toggle is already under way, in which case it reports false.
func (m *ServiceMenu) Toggle(done func(url string, err error)) bool {
	if !m.busy.CompareAndSwap(false, true) {
		return false
	}
	go func() {
		defer m.busy.Store(false)
		url, err := ToggleService(m.runner, m.lookupEnv)
		done(url, err)
		m.refresh()
	}()
	return true
}
