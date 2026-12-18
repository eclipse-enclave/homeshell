package terminal

import (
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTTYDevice(t *testing.T) {
	tests := []struct {
		name, ps, want string
	}{
		{name: "a macOS terminal", ps: "ttys023\n", want: "/dev/ttys023"},
		{name: "a Linux pseudo-terminal", ps: "pts/3\n", want: "/dev/pts/3"},
		{name: "padded", ps: "  ttys001  \n", want: "/dev/ttys001"},
		{name: "no terminal on macOS", ps: "??\n", want: ""},
		{name: "no terminal on Linux", ps: "?\n", want: ""},
		{name: "no such process", ps: "", want: ""},
		{name: "nothing a device is named", ps: "tty\" & (do shell script \"x\")\n", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ttyDevice(tt.ps); got != tt.want {
				t.Errorf("ttyDevice(%q) = %q, want %q", tt.ps, got, tt.want)
			}
		})
	}
}

func TestRaiseScript(t *testing.T) {
	script := raiseScript("/dev/ttys023")
	for _, want := range []string{
		`if application "Terminal" is not running then return false`,
		`if tty of aTab is "/dev/ttys023" then`,
		"set selected of aTab to true",
		"activate",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("raiseScript lacks %q:\n%s", want, script)
		}
	}
}

// The script is never run here, since that would move the windows of whoever
// runs the tests, but AppleScript can still say whether it is well formed.
func TestRaiseScriptCompiles(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("AppleScript is for macOS")
	}
	compiled := filepath.Join(t.TempDir(), "raise.scpt")
	if out, err := exec.Command("osacompile", "-o", compiled, "-e", raiseScript("/dev/ttys023")).CombinedOutput(); err != nil {
		t.Fatalf("osacompile: %v\n%s", err, out)
	}
}

type launcherOnly struct{}

func (launcherOnly) Launch(context.Context, []string, string) error { return nil }

type raisingLauncher struct {
	launcherOnly
	raised []int
}

func (r *raisingLauncher) Raise(_ context.Context, pid int) bool {
	r.raised = append(r.raised, pid)
	return true
}

func TestRaiseAsksOnlyALauncherThatCanForARealProcess(t *testing.T) {
	if Raise(context.Background(), launcherOnly{}, 4711) {
		t.Error("a launcher that cannot raise raised a window")
	}
	raiser := &raisingLauncher{}
	if Raise(context.Background(), raiser, 0) || len(raiser.raised) != 0 {
		t.Errorf("raised %v for no process", raiser.raised)
	}
	if !Raise(context.Background(), raiser, 4711) || len(raiser.raised) != 1 || raiser.raised[0] != 4711 {
		t.Errorf("raised %v, want the window of process 4711", raiser.raised)
	}
}
