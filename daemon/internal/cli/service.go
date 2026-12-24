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
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"time"

	"github.com/eclipsesource/homeshell/daemon/internal/launchagent"
	"github.com/eclipsesource/homeshell/daemon/internal/persist"
)

func init() {
	register(Command{
		Name:    "service",
		Summary: "Run the daemon as a macOS launch agent",
		Run:     runService,
	})
}

// The seams of the service verb, so tests drive it without launchd.
var (
	serviceGOOS       = runtime.GOOS
	newLaunchctl      = launchagent.System
	agentPath         = launchagent.DefaultPath
	readAgent         = launchagent.ReadFile
	serviceExecutable = resolvedExecutable
	agentReadyTimeout = 15 * time.Second
)

// serviceStatus is what `service status --json` prints.
type serviceStatus struct {
	Installed    bool   `json:"installed"`
	Loaded       bool   `json:"loaded"`
	Running      bool   `json:"running"`
	PID          int    `json:"pid,omitempty"`
	Binary       string `json:"binary,omitempty"`
	BinaryExists bool   `json:"binaryExists"`
	HomeDir      string `json:"homeDir,omitempty"`
	Addr         string `json:"addr,omitempty"`
}

type serviceSubcommand struct {
	name    string
	summary string
	run     func(env Env, args []string) int
}

func serviceSubcommands() []serviceSubcommand {
	return []serviceSubcommand{
		{"install", "Install the launch agent and hand the running daemon over to it", runServiceInstall},
		{"remove", "Stop the launch agent's daemon and remove the agent", runServiceRemove},
		{"status", "Report whether the launch agent is installed and running", runServiceStatus},
	}
}

func runService(env Env, args []string) int {
	if serviceGOOS != "darwin" {
		fmt.Fprintln(env.Stderr, "homeshell: homeshell service is not supported on this platform yet")
		return 1
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		writeServiceUsage(env.Stdout)
		return 0
	}
	for _, sub := range serviceSubcommands() {
		if sub.name == args[0] {
			return sub.run(env, args[1:])
		}
	}
	fmt.Fprintf(env.Stderr, "homeshell: unknown subcommand %q\n\n", args[0])
	writeServiceUsage(env.Stderr)
	return 2
}

func writeServiceUsage(out io.Writer) {
	fmt.Fprintln(out, "Usage: homeshell service <subcommand> [flags]")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Run the daemon as a launchd launch agent, so that launchd starts it on demand and")
	fmt.Fprintln(out, "HomeShell.app no longer owns it.")
	fmt.Fprintln(out)
	fmt.Fprintln(out, "Subcommands:")
	for _, sub := range serviceSubcommands() {
		fmt.Fprintf(out, "  %-9s %s\n", sub.name, sub.summary)
	}
}

func resolvedExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// installedAgent reads the agent's property list. installed is false when
// there is none.
func installedAgent() (path string, spec launchagent.Spec, installed bool, err error) {
	path, err = agentPath()
	if err != nil {
		return "", launchagent.Spec{}, false, err
	}
	if _, statErr := os.Stat(path); errors.Is(statErr, fs.ErrNotExist) {
		return path, launchagent.Spec{}, false, nil
	}
	spec, err = readAgent(path)
	return path, spec, true, err
}

func runServiceInstall(env Env, args []string) int {
	flags := flag.NewFlagSet("service install", flag.ContinueOnError)
	flags.SetOutput(env.Stderr)
	homeDir := flags.String("home-dir", "", "data directory the agent's daemon uses (default: the platform's)")
	addr := flags.String("addr", "", "listen address of the agent's daemon (host:port; default: the serve default)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := installService(env.Stdout, *homeDir, *addr); err != nil {
		fmt.Fprintf(env.Stderr, "homeshell: %v\n", err)
		return 1
	}
	return 0
}

func installService(out io.Writer, homeDir, addr string) error {
	if homeDir != "" {
		// launchd runs the agent from the root folder.
		absolute, err := filepath.Abs(homeDir)
		if err != nil {
			return err
		}
		homeDir = absolute
		persist.SetHomeDir(homeDir)
	}
	binary, err := serviceExecutable()
	if err != nil {
		return fmt.Errorf("finding the homeshell binary: %w", err)
	}
	if err := launchagent.Unsuitable(binary); err != nil {
		return err
	}
	dataDir, err := persist.DefaultDir()
	if err != nil {
		return err
	}
	path, old, installed, readErr := installedAgent()
	if path == "" {
		return readErr
	}
	launchctl := newLaunchctl()
	job, err := launchctl.Print()
	if err != nil {
		return err
	}

	env := map[string]string{}
	if installed && readErr == nil {
		for name, value := range old.Env {
			env[name] = value
		}
	}
	if xdg := os.Getenv("XDG_DATA_HOME"); homeDir == "" && xdg != "" {
		env["XDG_DATA_HOME"] = xdg
	}
	if len(env) == 0 {
		env = nil
	}
	spec := launchagent.Spec{Binary: binary, HomeDir: homeDir, Addr: addr,
		LogPath: filepath.Join(dataDir, spawnLogName), Env: env}
	changed := !installed || readErr != nil || !reflect.DeepEqual(old, spec)

	if job.Loaded && changed {
		if err := launchctl.Bootout(); err != nil {
			return err
		}
		if job.PID > 0 {
			waitForExit(job.PID, stopExitTimeout)
			removeStateIfOwnedBy(job.PID)
		}
	}
	if changed {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, launchagent.Render(spec), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(out, "installed the launch agent %s\n", path)
	} else {
		fmt.Fprintf(out, "the launch agent is already installed (%s)\n", path)
	}
	if changed || !job.Loaded {
		if err := launchctl.Bootstrap(path); err != nil {
			return err
		}
	}

	agentPID := 0
	if !changed && job.Running {
		agentPID = job.PID
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	state, phase, err := discoverPhase(ctx)
	cancel()
	if err != nil {
		return err
	}
	switch {
	case phase == daemonRunning && state.PID != agentPID:
		if err := stopDaemon(state.PID); err != nil {
			return err
		}
		fmt.Fprintf(out, "handing the daemon (pid %d) over to the launch agent\n", state.PID)
	case changed && job.Running:
	default:
		return nil
	}
	started, err := kickstartAgent(launchctl, spec.LogPath)
	if err != nil {
		return err
	}
	ctx, cancel = context.WithTimeout(context.Background(), agentReadyTimeout)
	defer cancel()
	state, err = waitForRunning(ctx, started)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "the launch agent's daemon is running (pid %d)\n", state.PID)
	return nil
}

// kickstartAgent starts the agent's daemon. Its output goes to the log, as a
// spawned daemon's does, so a failure to start reads the same.
func kickstartAgent(launchctl launchagent.Launchctl, logPath string) (startedDaemon, error) {
	rotateSpawnLog(logPath)
	var offset int64
	if info, err := os.Stat(logPath); err == nil {
		offset = info.Size()
	}
	if err := launchctl.Kickstart(); err != nil {
		return nil, err
	}
	return watchAgent(launchctl, logPath, offset), nil
}

func runServiceRemove(env Env, args []string) int {
	flags := flag.NewFlagSet("service remove", flag.ContinueOnError)
	flags.SetOutput(env.Stderr)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	path, spec, installed, err := installedAgent()
	if path == "" {
		fmt.Fprintf(env.Stderr, "homeshell: %v\n", err)
		return 1
	}
	launchctl := newLaunchctl()
	job, err := launchctl.Print()
	if err != nil {
		fmt.Fprintf(env.Stderr, "homeshell: %v\n", err)
		return 1
	}
	if !installed && !job.Loaded {
		fmt.Fprintln(env.Stdout, "no launch agent is installed")
		return 0
	}
	if job.Loaded {
		if err := launchctl.Bootout(); err != nil {
			fmt.Fprintf(env.Stderr, "homeshell: %v\n", err)
			return 1
		}
	}
	if job.PID > 0 {
		waitForExit(job.PID, stopExitTimeout)
		if spec.HomeDir != "" {
			persist.SetHomeDir(spec.HomeDir)
		}
		removeStateIfOwnedBy(job.PID)
	}
	if installed {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(env.Stderr, "homeshell: %v\n", err)
			return 1
		}
	}
	if job.Running {
		fmt.Fprintf(env.Stdout, "removed the launch agent; stopped daemon (pid %d)\n", job.PID)
	} else {
		fmt.Fprintln(env.Stdout, "removed the launch agent")
	}
	fmt.Fprintln(env.Stdout, "the next ensure-running or HomeShell launch starts a daemon directly")
	return 0
}

func runServiceStatus(env Env, args []string) int {
	flags := flag.NewFlagSet("service status", flag.ContinueOnError)
	flags.SetOutput(env.Stderr)
	asJSON := flags.Bool("json", false, "print the status as JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	status, path, err := readServiceStatus()
	if err != nil {
		fmt.Fprintf(env.Stderr, "homeshell: %v\n", err)
		return 1
	}
	if *asJSON {
		data, _ := json.Marshal(status)
		fmt.Fprintln(env.Stdout, string(data))
		return 0
	}
	if !status.Installed {
		fmt.Fprintln(env.Stdout, "launch agent: not installed")
		return 0
	}
	binary := status.Binary
	if !status.BinaryExists {
		binary += " (missing)"
	}
	fmt.Fprintf(env.Stdout, "launch agent: installed\n  loaded:  %t\n  running: %t\n", status.Loaded, status.Running)
	if status.PID > 0 {
		fmt.Fprintf(env.Stdout, "  pid:     %d\n", status.PID)
	}
	fmt.Fprintf(env.Stdout, "  binary:  %s\n  plist:   %s\n", binary, path)
	return 0
}

func readServiceStatus() (serviceStatus, string, error) {
	path, spec, installed, err := installedAgent()
	if err != nil {
		return serviceStatus{}, path, fmt.Errorf("reading %s: %w", path, err)
	}
	job, err := newLaunchctl().Print()
	if err != nil {
		return serviceStatus{}, path, err
	}
	status := serviceStatus{Installed: installed, Loaded: job.Loaded, Running: job.Running, PID: job.PID}
	if installed {
		status.Binary, status.HomeDir, status.Addr = spec.Binary, spec.HomeDir, spec.Addr
		info, err := os.Stat(spec.Binary)
		status.BinaryExists = err == nil && !info.IsDir()
	}
	return status, path, nil
}

// How watchAgent judges a kickstarted daemon: after the grace period, two
// polls in a row that find the job not running mean its daemon exited.
var (
	agentStartGrace   = 500 * time.Millisecond
	agentPollInterval = 250 * time.Millisecond
)

// agentDaemon is a daemon launchd started. There is no child to reap, so
// watchAgent asks launchd whether it is still running.
type agentDaemon struct {
	logPath   string
	logOffset int64
	exited    chan struct{}
	reason    string // set before exited closes
}

func watchAgent(launchctl launchagent.Launchctl, logPath string, logOffset int64) *agentDaemon {
	daemon := &agentDaemon{logPath: logPath, logOffset: logOffset, exited: make(chan struct{})}
	deadline := time.Now().Add(agentReadyTimeout)
	grace, interval := agentStartGrace, agentPollInterval
	go func() {
		time.Sleep(grace)
		misses := 0
		for time.Now().Before(deadline) {
			job, err := launchctl.Print()
			if err == nil && !job.Running {
				misses++
			} else {
				misses = 0
			}
			if misses == 2 {
				daemon.reason = "launchd reports it is not running"
				if job.LastExit != "" {
					daemon.reason += "; last exit code " + job.LastExit
				}
				close(daemon.exited)
				return
			}
			time.Sleep(interval)
		}
	}()
	return daemon
}

func (d *agentDaemon) died() <-chan struct{} { return d.exited }

func (d *agentDaemon) exitReason() string { return d.reason }

// hasDied reports whether started is an agent's daemon that exited.
func hasDied(started startedDaemon) bool {
	agent, ok := started.(*agentDaemon)
	if !ok {
		return false
	}
	select {
	case <-agent.exited:
		return true
	default:
		return false
	}
}

func (d *agentDaemon) logHint() string {
	return (&spawnedDaemon{logPath: d.logPath, logOffset: d.logOffset}).logHint()
}
