// Command homeshell-desktop is the native desktop shell for HomeShell. It is a
// thin window: it asks the homeshell CLI to ensure a daemon is running, then
// opens a system webview on the daemon's loopback URL. The daemon serves the UI
// and sets the HttpOnly auth cookie on that document, so the webview
// authenticates exactly like a browser (docs/ARCHITECTURE.md, "Desktop shell"). No UI
// assets are bundled here — doing so would break the daemon's loopback/cookie
// auth.
package main

import (
	"log"
	"os"
	"runtime"
	"sync"

	webview "github.com/webview/webview_go"

	"github.com/eclipsesource/homeshell/desktop/internal/appmenu"
	"github.com/eclipsesource/homeshell/desktop/internal/background"
	"github.com/eclipsesource/homeshell/desktop/internal/filepanel"
	"github.com/eclipsesource/homeshell/desktop/internal/launch"
	"github.com/eclipsesource/homeshell/desktop/internal/shell"
)

// version is set at build time via -ldflags "-X main.version=...".
var version string

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		// Also on stderr, for whoever started this from a terminal. A packaged
		// launch has none, which is why run() renders failures into the window.
		log.Fatalf("homeshell-desktop: %v", err)
	}
}

// run opens the window first and resolves the daemon URL second.
//
// The order is what makes a failure visible. Every packaged launch path (a
// .desktop entry, a double-clicked .app) has no stderr, so reporting a failed
// daemon launch by printing to it means the user double-clicks and nothing
// whatsoever happens.
// With a window already up, the same message can be rendered into it.
func run() (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			// webview.New panics when the system webview is missing. There is no
			// window to draw into in that case, so this one can only go to stderr.
			err = shell.WebviewFailure(recovered)
		}
	}()

	window := webview.New(false)
	// stopped closes when the window's run loop ends, so work waiting on the
	// main thread gives up instead of waiting for a callback that never runs.
	stopped := make(chan struct{})
	// pending counts the menu's background work, which must finish before the
	// window is destroyed.
	var pending sync.WaitGroup
	serviceMenu := launch.NewServiceMenu(launch.ExecRunner{}, os.Getenv)
	// launchErr and closed are touched only on the main thread — inside Dispatch,
	// and after Run returns — so neither needs synchronisation of its own.
	var launchErr error
	closed := false
	appmenu.Install(shell.AppName, window.Terminate, runInBackground(window, serviceMenu, &pending, stopped, &closed))
	window.SetTitle(shell.WindowTitle(version))
	window.SetSize(1280, 800, webview.HintNone)
	setUpZoom(window)
	filepanel.Install(window.Window())
	window.SetHtml(shell.StartingPage())

	// Resolve off the main thread. SetHtml only queues a load — nothing renders
	// until Run() below pumps the event loop — so resolving here would leave the
	// window showing an unpainted frame for the duration.
	resolved := make(chan struct{})
	go func() {
		defer close(resolved)
		if runtime.GOOS == "darwin" {
			launch.PrepareService(launch.ExecRunner{}, os.Getenv, serviceUI{window: window, stopped: stopped})
		}
		url, resolveErr := launch.ResolveURL(launch.ExecRunner{})
		if runtime.GOOS == "darwin" {
			serviceMenu.Ready()
		}
		window.Dispatch(func() {
			// Waiting on `resolved` below only guarantees this callback is
			// *queued* before Destroy, not that it will not run: the engine
			// destructor nulls its webview and then depletes the event queue, so
			// a callback queued while the user was closing the window executes
			// against a destroyed webview (GLib criticals on GTK). Nothing to
			// navigate to by then.
			if closed {
				return
			}
			if resolveErr != nil {
				launchErr = resolveErr
				window.SetHtml(shell.FailurePage(resolveErr))
				return
			}
			window.Navigate(url)
		})
	}()

	window.Run()
	closed = true
	close(stopped)

	// Still wait for the goroutine: Dispatch itself must not be called on a
	// destroyed webview. Closing the window mid-resolve makes this wait for
	// ensure-running's own timeout, which is bounded.
	<-resolved
	pending.Wait()
	window.Destroy()
	return launchErr
}

// runInBackground drives the Run in Background menu item on macOS:
// the item installs or removes the daemon's launch agent, then reloads the
// window from the daemon that serves it next. closed is read on the main
// thread only.
func runInBackground(window webview.WebView, menu *launch.ServiceMenu, pending *sync.WaitGroup,
	stopped <-chan struct{}, closed *bool) appmenu.Background {
	if runtime.GOOS != "darwin" {
		return appmenu.Background{}
	}
	return appmenu.Background{
		State: func() appmenu.BackgroundState {
			switch menu.State() {
			case launch.MenuOn:
				return appmenu.BackgroundOn
			case launch.MenuOff:
				return appmenu.BackgroundOff
			default:
				return appmenu.BackgroundDisabled
			}
		},
		Toggle: func() {
			pending.Add(1)
			started := menu.Toggle(func(url string, err error) {
				defer pending.Done()
				select {
				case <-stopped:
					return
				default:
				}
				window.Dispatch(func() {
					if *closed {
						return
					}
					if url != "" {
						window.Navigate(url)
					}
					if err != nil {
						background.ShowError(err)
					}
				})
			})
			if !started {
				pending.Done()
			}
		},
	}
}

// serviceUI asks the launch agent question for launch.PrepareService, which
// runs off the main thread: the question, a sheet on the window, and the error
// alert run on it through Dispatch.
type serviceUI struct {
	window  webview.WebView
	stopped <-chan struct{}
	prefs   background.Prefs
}

func (u serviceUI) Asked() bool { return u.prefs.Asked() }

func (u serviceUI) MarkAsked() { u.prefs.MarkAsked() }

func (u serviceUI) Ask() bool {
	answer := make(chan bool, 1)
	u.window.Dispatch(func() {
		background.AskInSheet(u.window.Window(), func(accepted bool) { answer <- accepted })
	})
	select {
	case accepted := <-answer:
		return accepted
	case <-u.stopped:
		return false
	}
}

func (u serviceUI) ShowError(err error) {
	done := make(chan struct{})
	u.window.Dispatch(func() {
		background.ShowError(err)
		close(done)
	})
	select {
	case <-done:
	case <-u.stopped:
	}
}
