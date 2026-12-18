package notify

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/eclipsesource/homeshell/daemon/internal/applescript"
)

// DesktopNotifier is the native (daemon-shown) delivery channel: it raises a
// platform notification with sound via the OS's notification tooling, the same
// os/exec hand-off strategy internal/terminal uses for opening terminals.
//
// It is best-effort by design: if the platform tool is missing or errors,
// the failure is logged and the daemon carries on. Delivery is asynchronous so
// a multi-hundred-millisecond spawn never stalls the Monitor's event loop.
//
// Commands about one session run in the order they were asked for, so a
// withdrawal never removes a notification posted after it.
type DesktopNotifier struct {
	// appShell is the desktop shell of the macOS app bundle the daemon runs
	// from, which notifies as the app; "" when the daemon runs from none.
	appShell string
	// show posts a notification and run runs a command; tests replace them.
	show func(ctx context.Context, notification Notification) error
	run  func(ctx context.Context, args []string) error

	mu sync.Mutex
	// clean holds the sessions withdrawn since their last notification, which
	// have nothing left to withdraw. It starts empty, so the first withdrawal
	// for a session also removes what an earlier daemon posted.
	clean map[SessionRef]bool
	// tails holds, per session, the end of its last queued command.
	tails map[SessionRef]chan struct{}
}

// NewDesktopNotifier returns the production native notifier.
func NewDesktopNotifier() *DesktopNotifier {
	notifier := &DesktopNotifier{
		run:   runCommand,
		clean: map[SessionRef]bool{},
		tails: map[SessionRef]chan struct{}{},
	}
	notifier.show = notifier.showNative
	if executable, err := os.Executable(); err == nil && runtime.GOOS == "darwin" {
		notifier.appShell = appNotifier(executable)
	}
	return notifier
}

// Deliver shows the notification natively. It returns immediately, running the
// platform command in the background.
func (d *DesktopNotifier) Deliver(ctx context.Context, notification Notification) {
	session := notification.session()
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.clean, session)
	d.enqueueLocked(session, func() {
		if err := d.show(ctx, notification); err != nil {
			slog.Warn("native notification failed", "error", err, "kind", notification.Kind)
		}
	})
}

// Withdraw removes the notifications the app posted about session. It returns
// immediately, and does nothing when the daemon runs outside the app, whose
// notifications cannot be addressed, or when nothing was posted about the
// session since its last withdrawal.
func (d *DesktopNotifier) Withdraw(ctx context.Context, session SessionRef) {
	if d.appShell == "" {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.clean[session] {
		return
	}
	d.clean[session] = true
	d.enqueueLocked(session, func() {
		if err := d.run(ctx, appWithdrawArgs(d.appShell, session)); err != nil {
			slog.Warn("withdrawing native notifications failed", "error", err, "session", session.SessionID)
		}
	})
}

// ForgetSession drops what the notifier remembers about a session that is gone.
func (d *DesktopNotifier) ForgetSession(session SessionRef) {
	d.mu.Lock()
	delete(d.clean, session)
	d.mu.Unlock()
}

// enqueueLocked runs job in the background after the jobs queued before it
// for the same session. The caller holds d.mu, so that the job's place in the
// queue agrees with what it recorded about the session.
func (d *DesktopNotifier) enqueueLocked(session SessionRef, job func()) {
	done := make(chan struct{})
	previous := d.tails[session]
	d.tails[session] = done
	go func() {
		if previous != nil {
			<-previous
		}
		job()
		close(done)
		d.mu.Lock()
		if d.tails[session] == done {
			delete(d.tails, session)
		}
		d.mu.Unlock()
	}()
}

// appWithdrawArgs builds the `homeshell-desktop notify --withdraw` invocation.
func appWithdrawArgs(appShell string, session SessionRef) []string {
	return []string{
		appShell, "notify", "--withdraw",
		"--project", session.ProjectID, "--workstream", session.WorkstreamID, "--session", session.SessionID,
	}
}

// showNative dispatches to the platform-specific command.
func (d *DesktopNotifier) showNative(ctx context.Context, notification Notification) error {
	switch runtime.GOOS {
	case "darwin":
		return showDarwin(ctx, d.appShell, notification)
	default:
		return showLinux(ctx, notification)
	}
}

// appNotifyNotAllowed is the exit status of `homeshell-desktop notify` when the
// user has turned the app's notifications off (desktop/cmd/homeshell-desktop).
const appNotifyNotAllowed = 3

// showDarwin posts the notification as the app when appShell names its desktop
// shell, so the notification carries the app's name and icon and a click on it
// brings the app forward. Otherwise, and when the app cannot post, osascript
// posts it, which attributes it to Script Editor. An app whose notifications
// the user has turned off gets no such second way round.
func showDarwin(ctx context.Context, appShell string, notification Notification) error {
	if appShell != "" {
		err := runCommand(ctx, appNotifyArgs(appShell, notification))
		if err == nil {
			return nil
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == appNotifyNotAllowed {
			return fmt.Errorf("notifications are turned off for the app: %w", err)
		}
		slog.Warn("could not notify as the app; using osascript", "error", err)
	}
	return runCommand(ctx, darwinArgs(notification))
}

// appNotifier is the desktop shell beside executable when both sit in a macOS
// app bundle, "" otherwise. The shell notifies as the app (`notify`).
func appNotifier(executable string) string {
	resolved, err := filepath.EvalSymlinks(executable)
	if err != nil {
		return ""
	}
	dir := filepath.Dir(resolved)
	contents := filepath.Dir(dir)
	if filepath.Base(dir) != "MacOS" || filepath.Base(contents) != "Contents" || filepath.Ext(filepath.Dir(contents)) != ".app" {
		return ""
	}
	shell := filepath.Join(dir, "homeshell-desktop")
	if info, err := os.Stat(shell); err != nil || info.IsDir() {
		return ""
	}
	return shell
}

// appNotifyArgs builds the `homeshell-desktop notify` invocation. The sound is
// a macOS system sound's name, empty for none. A notification about a session
// says which, so that a click on it can lead there.
func appNotifyArgs(appShell string, notification Notification) []string {
	args := []string{
		appShell, "notify",
		"--title", notification.Title, "--body", notification.Body, "--sound", darwinSound(notification.Sound),
	}
	if notification.ProjectID != "" {
		args = append(args,
			"--project", notification.ProjectID, "--workstream", notification.WorkstreamID,
			"--session", notification.SessionID, "--kind", notification.Kind)
	}
	return args
}

func runCommand(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("empty command")
	}
	return exec.CommandContext(ctx, args[0], args[1:]...).Run()
}

// showLinux posts the notification with notify-send, then best-effort plays a
// sound with a freedesktop sound player if one is installed.
//
// The notification server plays a sound of its own unless hinted not to, so it
// is left on only for an audible notification with no player installed. A
// player that is installed but fails leaves the notification silent.
func showLinux(ctx context.Context, notification Notification) error {
	var playerPath string
	player := linuxSoundCommand(notification.Sound)
	if player != nil {
		if path, err := exec.LookPath(player[0]); err == nil {
			playerPath = path
		}
	}
	if err := postLinux(ctx, notification, silentSound(notification.Sound) || playerPath != ""); err != nil {
		return err
	}
	if playerPath != "" {
		_ = exec.CommandContext(ctx, playerPath, player[1:]...).Run()
	}
	return nil
}

// --- pure command builders (GOOS-independent, unit-tested on any platform) ---

// darwinArgs builds the osascript invocation that shows a macOS notification.
func darwinArgs(notification Notification) []string {
	return []string{"osascript", "-e", darwinScript(notification)}
}

// darwinScript builds the AppleScript `display notification` statement. Each
// user string is a double-quoted AppleScript literal, so backslashes are
// escaped first (before the quotes they would otherwise double-escape), then
// double quotes — matching internal/terminal.darwinScript.
func darwinScript(notification Notification) string {
	script := fmt.Sprintf("display notification %s with title %s", applescript.Quote(notification.Body), applescript.Quote(notification.Title))
	if sound := darwinSound(notification.Sound); sound != "" {
		script += " sound name " + applescript.Quote(sound)
	}
	return script
}

// darwinSound maps a notification sound name to a built-in macOS system sound.
// Unknown names fall back to the default so a bad name never silences the
// notification.
func darwinSound(name string) string {
	if silentSound(name) {
		return ""
	}
	switch strings.ToLower(name) {
	case "", "default", "ping":
		return "Ping"
	case "chime", "glass":
		return "Glass"
	case "hero":
		return "Hero"
	case "submarine":
		return "Submarine"
	case "pop":
		return "Pop"
	default:
		return "Ping"
	}
}

// silentSound reports whether a sound name means "no sound".
func silentSound(name string) bool {
	switch strings.ToLower(name) {
	case SilentSound, "silent":
		return true
	default:
		return false
	}
}

// postLinux runs notify-send, with the freedesktop suppress-sound hint if
// suppressServerSound. Older notify-send builds reject boolean hints, so a
// failure retries with the hint typed int.
func postLinux(ctx context.Context, notification Notification, suppressServerSound bool) error {
	if !suppressServerSound {
		return runCommand(ctx, linuxArgs(notification, ""))
	}
	if err := runCommand(ctx, linuxArgs(notification, "boolean:suppress-sound:true")); err == nil {
		return nil
	}
	return runCommand(ctx, linuxArgs(notification, "int:suppress-sound:1"))
}

// linuxArgs builds the notify-send invocation, with the given hint unless it is
// empty. Arguments are passed directly to exec (no shell); the "--" keeps a title
// or body that starts with "-" (agent titles, project names) from parsing as an option.
func linuxArgs(notification Notification, hint string) []string {
	args := []string{"notify-send", "--app-name=HomeShell"}
	if hint != "" {
		args = append(args, "--hint="+hint)
	}
	return append(args, "--", notification.Title, notification.Body)
}

// linuxSoundCommand returns a best-effort sound-player command for the given
// sound name, or nil to play nothing. It uses freedesktop sound names via
// canberra-gtk-play, which is present on most desktops; a missing binary is
// handled by the caller.
func linuxSoundCommand(name string) []string {
	if event := freedesktopSound(name); event != "" {
		return []string{"canberra-gtk-play", "-i", event}
	}
	return nil
}

func freedesktopSound(name string) string {
	if silentSound(name) {
		return ""
	}
	switch strings.ToLower(name) {
	case "", "default", "ping", "chime", "glass":
		return "message-new-instant"
	case "bell":
		return "bell"
	case "complete":
		return "complete"
	default:
		return "message-new-instant"
	}
}
