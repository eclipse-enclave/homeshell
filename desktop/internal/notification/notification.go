// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

// Package notification posts notifications as the HomeShell app. The desktop
// shell runs it for the daemon as `homeshell-desktop notify`: a notification
// belongs to the app whose bundle the posting executable is in, so the daemon,
// which has no bundle of its own, cannot post one that leads back to HomeShell.
package notification

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
)

// Command is the first argument that makes the desktop shell post a
// notification and exit, opening no window.
const Command = "notify"

// Exit statuses of the notify command. The daemon tells StatusNotAllowed from
// the others (daemon/internal/notify).
const (
	StatusPosted = 0
	StatusFailed = 1
	StatusUsage  = 2
	// StatusNotAllowed says the user has turned the app's notifications off.
	StatusNotAllowed = 3
)

// ErrNotAllowed says the user has turned the app's notifications off.
var ErrNotAllowed = errors.New("notifications are turned off for HomeShell")

// OpenedEvent is the window event that tells the page the user clicked a
// notification. Its detail is the notification's Target.
const OpenedEvent = "homeshell:notification-opened"

// Notification is what one notification shows.
type Notification struct {
	Title string
	Body  string
	// Sound names a system sound, such as "Glass"; empty plays none.
	Sound string
	// Target is where a click on the notification leads; zero leads nowhere.
	Target Target
}

// Target is the session a notification is about, in the page's terms.
type Target struct {
	ProjectID    string `json:"projectId"`
	WorkstreamID string `json:"workstreamId"`
	SessionID    string `json:"sessionId"`
	// Kind is why the daemon raised the notification, such as "waiting". The
	// page shows the session to suit.
	Kind string `json:"kind,omitempty"`
}

// Action is what the user did with a notification.
type Action string

const (
	// ActionShow is a click on the notification itself.
	ActionShow Action = "show"
	// ActionTerminal is a click on its Open Terminal button.
	ActionTerminal Action = "terminal"
)

// Respond does what the user asked of the notification about target. A click
// on the notification shows the session in the app. The button opens the
// session's terminal and leaves the app where it is, unless the terminal will
// not open: then the app shows the session, where its Open action says why.
func Respond(target Target, action Action, openTerminal func(Target) error, show func(Target)) {
	if action == ActionTerminal && openTerminal(target) == nil {
		return
	}
	show(target)
}

// OpenScript is the JavaScript that tells the page the user clicked the
// notification about target.
func OpenScript(target Target) string {
	// Marshalling a struct of strings cannot fail, and escapes what would end
	// a script.
	detail, _ := json.Marshal(target)
	return fmt.Sprintf("window.dispatchEvent(new CustomEvent(%q,{detail:%s}))", OpenedEvent, detail)
}

// encodeTarget is what a notification carries to say what it is about, empty
// when it is about no project.
func encodeTarget(target Target) string {
	if target.ProjectID == "" {
		return ""
	}
	payload, _ := json.Marshal(target)
	return string(payload)
}

// decodeTarget reads what encodeTarget wrote. It reports false for a
// notification about no project.
func decodeTarget(payload string) (Target, bool) {
	var target Target
	if err := json.Unmarshal([]byte(payload), &target); err != nil || target.ProjectID == "" {
		return Target{}, false
	}
	return target, true
}

// identifierFor is the identifier of a notification about target: one per
// session and kind, so that a new notification replaces the last of its kind
// for the session. It is empty for a notification about no project.
func identifierFor(target Target) string {
	if target.ProjectID == "" {
		return ""
	}
	return sessionPrefix(target) + target.Kind
}

// sessionPrefix begins the identifier of every notification about target's
// session, and of no other session's.
func sessionPrefix(target Target) string {
	return "homeshell." + target.ProjectID + "." + target.WorkstreamID + "." + target.SessionID + "."
}

// Center is what the notify command does its work with: Post and Withdraw, or
// stand-ins in tests.
type Center struct {
	Post     func(Notification) error
	Withdraw func(Target) error
}

// Run is the notify command: it posts the notification its flags describe, or
// with --withdraw removes the session's notifications, and returns the exit
// status, explaining a failure on stderr.
func Run(args []string, center Center, stderr io.Writer) int {
	var notification Notification
	var withdraw bool
	flags := flag.NewFlagSet(Command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&notification.Title, "title", "", "the notification's title (required)")
	flags.StringVar(&notification.Body, "body", "", "the text under the title")
	flags.StringVar(&notification.Sound, "sound", "", "a system sound to play, by name")
	flags.StringVar(&notification.Target.ProjectID, "project", "", "the project the notification is about")
	flags.StringVar(&notification.Target.WorkstreamID, "workstream", "", "the workstream it is about")
	flags.StringVar(&notification.Target.SessionID, "session", "", "the session it is about")
	flags.StringVar(&notification.Target.Kind, "kind", "", "why it was raised, such as waiting")
	flags.BoolVar(&withdraw, "withdraw", false, "remove the session's notifications instead of posting")
	if err := flags.Parse(args); err != nil {
		return StatusUsage
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "%s: unexpected argument %q\n", Command, flags.Arg(0))
		return StatusUsage
	}
	if withdraw {
		return runWithdraw(flags, notification.Target, center.Withdraw, stderr)
	}
	if notification.Title == "" {
		fmt.Fprintf(stderr, "%s: --title is required\n", Command)
		return StatusUsage
	}
	err := center.Post(notification)
	switch {
	case err == nil:
		return StatusPosted
	case errors.Is(err, ErrNotAllowed):
		fmt.Fprintf(stderr, "%s: %v\n", Command, err)
		return StatusNotAllowed
	default:
		fmt.Fprintf(stderr, "%s: %v\n", Command, err)
		return StatusFailed
	}
}

// runWithdraw removes the notifications about target's session. It takes the
// session's flags only.
func runWithdraw(flags *flag.FlagSet, target Target, withdraw func(Target) error, stderr io.Writer) int {
	allowed := map[string]bool{"withdraw": true, "project": true, "workstream": true, "session": true}
	var refused string
	flags.Visit(func(f *flag.Flag) {
		if !allowed[f.Name] && refused == "" {
			refused = f.Name
		}
	})
	if refused != "" {
		fmt.Fprintf(stderr, "%s: --%s does not go with --withdraw\n", Command, refused)
		return StatusUsage
	}
	if target.ProjectID == "" || target.WorkstreamID == "" || target.SessionID == "" {
		fmt.Fprintf(stderr, "%s: --withdraw needs --project, --workstream, and --session\n", Command)
		return StatusUsage
	}
	if err := withdraw(target); err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", Command, err)
		return StatusFailed
	}
	return StatusPosted
}
