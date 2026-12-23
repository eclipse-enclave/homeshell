package terminal

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Raiser is an optional Launcher capability: bringing forward the terminal
// window a process already runs in, where a new window would be one too many.
type Raiser interface {
	// Raise brings the window that process pid runs in to the front and
	// reports whether it did. It did not when the process has no terminal, or
	// has one in an emulator that cannot be asked for it.
	Raise(ctx context.Context, pid int) bool
}

// Raise brings forward the terminal window process pid runs in, when launcher
// can, and reports whether a window came forward. A pid of 0 is no process.
func Raise(ctx context.Context, launcher Launcher, pid int) bool {
	raiser, ok := launcher.(Raiser)
	return ok && pid > 0 && raiser.Raise(ctx, pid)
}

// raiseTimeout bounds the search for a window. Terminal.app answers in well
// under a second; a hung one must not hold an Open up.
const raiseTimeout = 5 * time.Second

// Raise finds the window by the process's controlling terminal, which only
// Terminal.app lets a script ask its tabs for. Whichever emulator the
// preference names, the window is where the process already runs.
func (l OSLauncher) Raise(ctx context.Context, pid int) bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, raiseTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "tty=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return false
	}
	tty := ttyDevice(string(out))
	if tty == "" {
		return false
	}
	out, err = exec.CommandContext(ctx, "osascript", "-e", raiseScript(tty)).Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// ttyDevice is the device of the terminal `ps -o tty=` printed, as in
// /dev/ttys003, or "" when the process has none. A name is letters, digits,
// and slashes, so the device needs no escaping in a script.
func ttyDevice(psOutput string) string {
	name := strings.TrimSpace(psOutput)
	if name == "" {
		return ""
	}
	for _, char := range name {
		isLetter := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z')
		if !isLetter && (char < '0' || char > '9') && char != '/' {
			return ""
		}
	}
	return "/dev/" + name
}

// raiseScript builds the AppleScript that selects the Terminal.app tab on tty,
// brings its window and Terminal forward, and returns whether it found the
// tab. It does not start a Terminal that is not running. The window is named
// by its id once found: bringing it forward renumbers the windows. tty is a
// ttyDevice.
func raiseScript(tty string) string {
	return fmt.Sprintf(`if application "Terminal" is not running then return false
tell application "Terminal"
	repeat with aWindow in windows
		try
			repeat with aTab in tabs of aWindow
				if tty of aTab is "%s" then
					set windowID to id of aWindow
					set selected of aTab to true
					set miniaturized of window id windowID to false
					set frontmost of window id windowID to true
					activate
					return true
				end if
			end repeat
		end try
	end repeat
end tell
return false`, tty)
}
