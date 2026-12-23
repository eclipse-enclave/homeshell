package notify

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDarwinScript(t *testing.T) {
	tests := []struct {
		name string
		n    Notification
		want string
	}{
		{
			name: "title body and default sound",
			n:    Notification{Title: "Implement is waiting for input", Body: "alpha · feature/x", Sound: "default"},
			want: `display notification "alpha · feature/x" with title "Implement is waiting for input" sound name "Ping"`,
		},
		{
			name: "chime maps to Glass",
			n:    Notification{Title: "t", Body: "b", Sound: "chime"},
			want: `display notification "b" with title "t" sound name "Glass"`,
		},
		{
			name: "silent omits the sound clause",
			n:    Notification{Title: "t", Body: "b", Sound: "none"},
			want: `display notification "b" with title "t"`,
		},
		{
			name: "double quotes are escaped",
			n:    Notification{Title: `say "hi"`, Body: "b", Sound: "none"},
			want: `display notification "b" with title "say \"hi\""`,
		},
		{
			name: "backslashes are escaped before quotes",
			n:    Notification{Title: `a\b`, Body: "b", Sound: "none"},
			want: `display notification "b" with title "a\\b"`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := darwinScript(tt.n)
			if got != tt.want {
				t.Errorf("darwinScript =\n  %q\nwant\n  %q", got, tt.want)
			}
		})
	}
}

func TestDarwinArgs(t *testing.T) {
	args := darwinArgs(Notification{Title: "t", Body: "b"})
	if len(args) != 3 || args[0] != "osascript" || args[1] != "-e" {
		t.Fatalf("unexpected args: %v", args)
	}
}

// Title and body come after "--": both carry agent- and user-chosen text that
// notify-send would otherwise parse as options.
func TestLinuxArgs(t *testing.T) {
	notification := Notification{Title: "Waiting", Body: "alpha · feature/x"}
	optionShaped := Notification{Title: "--app-name=Evil waiting", Body: "-? · feature/x"}
	tests := []struct {
		notification Notification
		hint         string
		want         []string
	}{
		{notification, "", []string{"notify-send", "--app-name=HomeShell", "--", "Waiting", "alpha · feature/x"}},
		{notification, "int:suppress-sound:1", []string{"notify-send", "--app-name=HomeShell", "--hint=int:suppress-sound:1", "--", "Waiting", "alpha · feature/x"}},
		{optionShaped, "", []string{"notify-send", "--app-name=HomeShell", "--", "--app-name=Evil waiting", "-? · feature/x"}},
	}
	for _, tt := range tests {
		if got := linuxArgs(tt.notification, tt.hint); !slices.Equal(got, tt.want) {
			t.Errorf("linuxArgs(%q, hint %q) = %v, want %v", tt.notification.Title, tt.hint, got, tt.want)
		}
	}
}

func TestLinuxSoundCommand(t *testing.T) {
	if cmd := linuxSoundCommand("none"); cmd != nil {
		t.Errorf("silent sound should yield no player, got %v", cmd)
	}
	cmd := linuxSoundCommand("default")
	if len(cmd) == 0 || cmd[0] != "canberra-gtk-play" {
		t.Errorf("default sound should use canberra-gtk-play, got %v", cmd)
	}
}

// showLinux must leave exactly one sound source on, and none for a silent
// notification: the notification server plays a sound of its own unless the
// suppress-sound hint says otherwise. Stub notify-send and canberra-gtk-play
// binaries record what the daemon actually ran.
func TestShowLinuxPlaysAtMostOneSound(t *testing.T) {
	const suppress = "--hint=boolean:suppress-sound:true"
	tests := []struct {
		name            string
		sound           string
		playerInstalled bool
		// oldNotifySend rejects boolean hints, as older notify-send builds do.
		oldNotifySend bool
		wantHint      string
		wantPlayed    bool
	}{
		{name: "silent with a player installed", sound: "none", playerInstalled: true, wantHint: suppress},
		{name: "silent without a player", sound: "none", wantHint: suppress},
		{name: "audible with a player plays the chosen sound only", sound: "chime", playerInstalled: true, wantHint: suppress, wantPlayed: true},
		{name: "audible without a player leaves the server's sound on", sound: "chime"},
		{name: "an old notify-send gets the hint typed int", sound: "none", oldNotifySend: true, wantHint: "--hint=int:suppress-sound:1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binDir := t.TempDir()
			logPath := filepath.Join(binDir, "calls.log")
			stub := func(name, guard string) {
				script := "#!/bin/sh\n" + guard + "printf '%s\\n' \"" + name + "\" \"$@\" >> \"" + logPath + "\"\n"
				if err := os.WriteFile(filepath.Join(binDir, name), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			guard := ""
			if tt.oldNotifySend {
				guard = "case \"$*\" in *--hint=boolean:*) exit 1;; esac\n"
			}
			stub("notify-send", guard)
			if tt.playerInstalled {
				stub("canberra-gtk-play", "")
			}
			t.Setenv("PATH", binDir)

			if err := showLinux(context.Background(), Notification{Title: "t", Body: "b", Sound: tt.sound}); err != nil {
				t.Fatalf("showLinux: %v", err)
			}
			data, err := os.ReadFile(logPath)
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			var hint string
			for _, line := range lines {
				if strings.HasPrefix(line, "--hint=") {
					hint = line
				}
			}
			if hint != tt.wantHint {
				t.Errorf("hint = %q, want %q; calls:\n%s", hint, tt.wantHint, data)
			}
			if got := slices.Contains(lines, "canberra-gtk-play"); got != tt.wantPlayed {
				t.Errorf("player ran = %v, want %v; calls:\n%s", got, tt.wantPlayed, data)
			}
		})
	}
}

func TestAppNotifier(t *testing.T) {
	root := t.TempDir()
	macOS := filepath.Join(root, "HomeShell.app", "Contents", "MacOS")
	loose := filepath.Join(root, "bin")
	bare := filepath.Join(root, "Bare.app", "Contents", "MacOS")
	for _, dir := range []string{macOS, loose, bare} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{
		filepath.Join(macOS, "homeshell"), filepath.Join(macOS, "homeshell-desktop"),
		filepath.Join(loose, "homeshell"), filepath.Join(loose, "homeshell-desktop"),
		filepath.Join(bare, "homeshell"),
	} {
		if err := os.WriteFile(file, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	linked := filepath.Join(root, "linked")
	if err := os.Symlink(filepath.Join(macOS, "homeshell"), linked); err != nil {
		t.Fatal(err)
	}
	shell, err := filepath.EvalSymlinks(filepath.Join(macOS, "homeshell-desktop"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		executable string
		want       string
	}{
		{"the daemon in an app bundle", filepath.Join(macOS, "homeshell"), shell},
		{"a link to the daemon in an app bundle", linked, shell},
		{"a daemon outside any bundle", filepath.Join(loose, "homeshell"), ""},
		{"a bundle without the desktop shell", filepath.Join(bare, "homeshell"), ""},
		{"an executable that is not there", filepath.Join(root, "gone"), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := appNotifier(tt.executable); got != tt.want {
				t.Errorf("appNotifier(%q) = %q, want %q", tt.executable, got, tt.want)
			}
		})
	}
}

func TestAppNotifyArgs(t *testing.T) {
	got := appNotifyArgs("/Applications/HomeShell.app/Contents/MacOS/homeshell-desktop",
		Notification{Title: "Implement is waiting for input", Body: "alpha · feature/x", Sound: "chime"})
	want := []string{
		"/Applications/HomeShell.app/Contents/MacOS/homeshell-desktop", "notify",
		"--title", "Implement is waiting for input", "--body", "alpha · feature/x", "--sound", "Glass",
	}
	if !slices.Equal(got, want) {
		t.Errorf("appNotifyArgs = %q, want %q", got, want)
	}
	about := appNotifyArgs("shell", Notification{
		Kind: KindWaiting, Title: "t", Body: "b", Sound: "none",
		ProjectID: "p1", WorkstreamID: "w1", SessionID: "s1",
	})
	wantAbout := []string{
		"shell", "notify", "--title", "t", "--body", "b", "--sound", "",
		"--project", "p1", "--workstream", "w1", "--session", "s1", "--kind", "waiting",
	}
	if !slices.Equal(about, wantAbout) {
		t.Errorf("appNotifyArgs for a session's notification = %q, want %q", about, wantAbout)
	}
	silent := appNotifyArgs("shell", Notification{Title: "t", Body: "b", Sound: "none"})
	if want := []string{"shell", "notify", "--title", "t", "--body", "b", "--sound", ""}; !slices.Equal(silent, want) {
		t.Errorf("appNotifyArgs for a silent notification = %q, want %q", silent, want)
	}
}

// showDarwin notifies as the app when the daemon runs from one, and falls back
// to osascript unless the user has turned the app's notifications off. Stub
// binaries record what the daemon ran.
func TestShowDarwinNotifiesAsTheAppWhenItCan(t *testing.T) {
	tests := []struct {
		name      string
		inApp     bool
		shellExit int
		wantCalls []string
		wantErr   bool
	}{
		{name: "outside an app bundle", wantCalls: []string{"osascript"}},
		{name: "from the app", inApp: true, wantCalls: []string{"homeshell-desktop"}},
		{name: "from an app that cannot notify", inApp: true, shellExit: 1, wantCalls: []string{"homeshell-desktop", "osascript"}},
		{name: "from an app whose notifications are off", inApp: true, shellExit: appNotifyNotAllowed, wantCalls: []string{"homeshell-desktop"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			binDir := t.TempDir()
			logPath := filepath.Join(binDir, "calls.log")
			stub := func(name string, exit int) string {
				path := filepath.Join(binDir, name)
				script := "#!/bin/sh\nprintf '%s\\n' \"" + name + "\" >> \"" + logPath + "\"\nexit " + strconv.Itoa(exit) + "\n"
				if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
				return path
			}
			stub("osascript", 0)
			t.Setenv("PATH", binDir)
			shell := ""
			if tt.inApp {
				shell = stub("homeshell-desktop", tt.shellExit)
			}

			err := showDarwin(context.Background(), shell, Notification{Title: "t", Body: "b", Sound: "none"})
			if (err != nil) != tt.wantErr {
				t.Errorf("showDarwin error = %v, want an error: %v", err, tt.wantErr)
			}
			logged, _ := os.ReadFile(logPath)
			if got := strings.Fields(string(logged)); !slices.Equal(got, tt.wantCalls) {
				t.Errorf("ran %q, want %q", got, tt.wantCalls)
			}
		})
	}
}

// recordingNotifier is a DesktopNotifier with an app shell whose posts and
// withdrawals are recorded, in the order they run, instead of run.
func recordingNotifier(t *testing.T) (*DesktopNotifier, <-chan string) {
	t.Helper()
	calls := make(chan string, 16)
	notifier := NewDesktopNotifier()
	notifier.appShell = "/Applications/HomeShell.app/Contents/MacOS/homeshell-desktop"
	notifier.show = func(_ context.Context, notification Notification) error {
		calls <- "post " + notification.SessionID
		return nil
	}
	notifier.run = func(_ context.Context, args []string) error {
		calls <- "withdraw " + args[len(args)-1]
		return nil
	}
	return notifier, calls
}

func nextCall(t *testing.T, calls <-chan string) string {
	t.Helper()
	select {
	case call := <-calls:
		return call
	case <-time.After(2 * time.Second):
		t.Fatal("no command ran")
		return ""
	}
}

func noMoreCalls(t *testing.T, calls <-chan string) {
	t.Helper()
	select {
	case call := <-calls:
		t.Errorf("unexpected command %q", call)
	case <-time.After(50 * time.Millisecond):
	}
}

var sessionS = SessionRef{ProjectID: "p", WorkstreamID: "w", SessionID: "s"}

func aboutS() Notification {
	return Notification{Kind: KindWaiting, Title: "t", ProjectID: "p", WorkstreamID: "w", SessionID: "s"}
}

func TestAppWithdrawArgs(t *testing.T) {
	got := appWithdrawArgs("/app/homeshell-desktop", sessionS)
	want := []string{"/app/homeshell-desktop", "notify", "--withdraw", "--project", "p", "--workstream", "w", "--session", "s"}
	if !slices.Equal(got, want) {
		t.Errorf("appWithdrawArgs = %q, want %q", got, want)
	}
}

func TestWithdrawWithoutAnAppShellRunsNothing(t *testing.T) {
	notifier, calls := recordingNotifier(t)
	notifier.appShell = ""
	notifier.Withdraw(context.Background(), sessionS)
	noMoreCalls(t, calls)
}

func TestFirstWithdrawAfterStartRuns(t *testing.T) {
	notifier, calls := recordingNotifier(t)
	notifier.Withdraw(context.Background(), sessionS)
	if call := nextCall(t, calls); call != "withdraw s" {
		t.Errorf("ran %q, want a withdrawal", call)
	}
}

func TestWithdrawRunsOnceUntilTheNextNotification(t *testing.T) {
	notifier, calls := recordingNotifier(t)
	ctx := context.Background()
	notifier.Withdraw(ctx, sessionS)
	nextCall(t, calls)
	notifier.Withdraw(ctx, sessionS)
	noMoreCalls(t, calls)

	notifier.Deliver(ctx, aboutS())
	nextCall(t, calls)
	notifier.Withdraw(ctx, sessionS)
	if call := nextCall(t, calls); call != "withdraw s" {
		t.Errorf("ran %q after a new notification, want a withdrawal", call)
	}
}

func TestForgetSessionWithdrawsAgain(t *testing.T) {
	notifier, calls := recordingNotifier(t)
	ctx := context.Background()
	notifier.Withdraw(ctx, sessionS)
	nextCall(t, calls)
	notifier.ForgetSession(sessionS)
	notifier.Withdraw(ctx, sessionS)
	if call := nextCall(t, calls); call != "withdraw s" {
		t.Errorf("ran %q, want a withdrawal", call)
	}
}

func TestCommandsForOneSessionRunInOrder(t *testing.T) {
	notifier, calls := recordingNotifier(t)
	release := make(chan struct{})
	show := notifier.show
	first := true
	notifier.show = func(ctx context.Context, notification Notification) error {
		if first {
			first = false
			<-release
		}
		return show(ctx, notification)
	}
	ctx := context.Background()
	notifier.Deliver(ctx, aboutS())
	notifier.Withdraw(ctx, sessionS)
	notifier.Deliver(ctx, aboutS())
	close(release)
	var got []string
	for range 3 {
		got = append(got, nextCall(t, calls))
	}
	if want := []string{"post s", "withdraw s", "post s"}; !slices.Equal(got, want) {
		t.Errorf("ran %q, want %q", got, want)
	}
}

// A post and a withdrawal racing for one session run in the order that the
// notifier's memory of the session agrees with: it is clean exactly when the
// withdrawal ran last.
func TestRacingPostAndWithdrawalAgreeWithTheCleanSet(t *testing.T) {
	ctx := context.Background()
	notification := Notification{Kind: KindWaiting, ProjectID: "p", WorkstreamID: "w", SessionID: "s"}
	for round := range 20000 {
		notifier, calls := recordingNotifier(t)
		notifier.Deliver(ctx, notification)
		nextCall(t, calls)
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() { defer wg.Done(); <-start; notifier.Deliver(ctx, notification) }()
		go func() { defer wg.Done(); <-start; notifier.Withdraw(ctx, sessionS) }()
		close(start)
		wg.Wait()
		nextCall(t, calls)
		last := nextCall(t, calls)
		notifier.mu.Lock()
		clean := notifier.clean[sessionS]
		notifier.mu.Unlock()
		if clean != (last == "withdraw s") {
			t.Fatalf("round %d: %q ran last but the session is clean=%v", round, last, clean)
		}
	}
}
