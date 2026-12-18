package cli

import (
	"strings"
	"testing"

	"github.com/eclipsesource/homeshell/daemon/internal/daemonstate"
	"github.com/eclipsesource/homeshell/daemon/internal/launchagent"
)

func TestStatusRunning(t *testing.T) {
	isolateStateFile(t)
	liveDaemon(t)

	code, stdout, _ := runVerb(runStatus, nil)
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if !strings.HasPrefix(stdout, "running") {
		t.Errorf("stdout = %q, want it to start with %q", stdout, "running")
	}
	for _, want := range []string{"1.2.3", "pid", "daemon", statePath()} {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout = %q, want it to contain %q", stdout, want)
		}
	}
}

func TestStatusNotRunning(t *testing.T) {
	isolateStateFile(t)

	code, stdout, _ := runVerb(runStatus, nil)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stdout, "not running") {
		t.Errorf("stdout = %q, want it to report not running", stdout)
	}
}

func TestStatusStale(t *testing.T) {
	isolateStateFile(t)
	writeStaleState(t)

	code, stdout, _ := runVerb(runStatus, nil)
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	if !strings.Contains(stdout, "stale") {
		t.Errorf("stdout = %q, want it to mention a stale state file", stdout)
	}
}

func TestStatusNamesTheLaunchAgent(t *testing.T) {
	for _, tt := range []struct {
		name     string
		agentPID func(daemonPID int) int
		want     bool
	}{
		{"the agent's daemon", func(pid int) int { return pid }, true},
		{"another daemon", func(pid int) int { return pid + 1 }, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolateStateFile(t)
			liveDaemon(t)
			state, err := daemonstate.Read()
			if err != nil {
				t.Fatal(err)
			}
			launchctl := stubAgent(t, "", "")
			launchctl.job = launchagent.Job{Loaded: true, Running: true, PID: tt.agentPID(state.PID)}

			_, stdout, _ := runVerb(runStatus, nil)
			line := "  launchd:    org.eclipse.homeshell.daemon\n"
			if got := strings.Contains(stdout, line); got != tt.want {
				t.Errorf("stdout = %q, contains the launchd line = %t, want %t", stdout, got, tt.want)
			}
		})
	}
}
