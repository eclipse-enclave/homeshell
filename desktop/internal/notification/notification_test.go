// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package notification

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	full := []string{"--title", "Implement is waiting for input", "--body", "alpha · feature/x", "--sound", "Glass"}
	tests := []struct {
		name       string
		args       []string
		postErr    error
		wantStatus int
		wantPosted *Notification
		wantStderr string
	}{
		{
			name:       "posts what the flags say",
			args:       full,
			wantStatus: StatusPosted,
			wantPosted: &Notification{Title: "Implement is waiting for input", Body: "alpha · feature/x", Sound: "Glass"},
		},
		{
			name:       "a body and a sound are optional",
			args:       []string{"--title", "t"},
			wantStatus: StatusPosted,
			wantPosted: &Notification{Title: "t"},
		},
		{
			name: "says which session the notification is about",
			args: []string{
				"--title", "t", "--project", "p1", "--workstream", "w1", "--session", "s1", "--kind", "waiting",
			},
			wantStatus: StatusPosted,
			wantPosted: &Notification{
				Title:  "t",
				Target: Target{ProjectID: "p1", WorkstreamID: "w1", SessionID: "s1", Kind: "waiting"},
			},
		},
		{
			name:       "notifications turned off for the app",
			args:       full,
			postErr:    ErrNotAllowed,
			wantStatus: StatusNotAllowed,
			wantPosted: &Notification{Title: "Implement is waiting for input", Body: "alpha · feature/x", Sound: "Glass"},
			wantStderr: ErrNotAllowed.Error(),
		},
		{
			name:       "any other failure",
			args:       full,
			postErr:    errors.New("no notification center"),
			wantStatus: StatusFailed,
			wantPosted: &Notification{Title: "Implement is waiting for input", Body: "alpha · feature/x", Sound: "Glass"},
			wantStderr: "no notification center",
		},
		{name: "no title", args: []string{"--body", "b"}, wantStatus: StatusUsage, wantStderr: "--title"},
		{name: "an unknown flag", args: []string{"--title", "t", "--badge", "3"}, wantStatus: StatusUsage, wantStderr: "badge"},
		{name: "a stray argument", args: []string{"--title", "t", "extra"}, wantStatus: StatusUsage, wantStderr: "extra"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var posted *Notification
			var stderr bytes.Buffer
			status := Run(tt.args, Center{
				Post: func(notification Notification) error {
					posted = &notification
					return tt.postErr
				},
				Withdraw: func(Target) error {
					t.Error("withdrew while posting")
					return nil
				},
			}, &stderr)
			if status != tt.wantStatus {
				t.Errorf("status = %d, want %d", status, tt.wantStatus)
			}
			if (posted == nil) != (tt.wantPosted == nil) || (posted != nil && *posted != *tt.wantPosted) {
				t.Errorf("posted %+v, want %+v", posted, tt.wantPosted)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) || (tt.wantStderr == "" && stderr.Len() > 0) {
				t.Errorf("stderr = %q, want it to mention %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestTargetSurvivesTheNotification(t *testing.T) {
	target := Target{ProjectID: "p1", WorkstreamID: "w1", SessionID: "s1", Kind: "waiting"}
	got, ok := decodeTarget(encodeTarget(target))
	if !ok || got != target {
		t.Errorf("decodeTarget(encodeTarget(%+v)) = %+v, %v", target, got, ok)
	}
	if payload := encodeTarget(Target{Kind: "test"}); payload != "" {
		t.Errorf("a notification about no project carries %q, want nothing", payload)
	}
	for _, payload := range []string{"", "not json", `{"workstreamId":"w1"}`} {
		if got, ok := decodeTarget(payload); ok {
			t.Errorf("decodeTarget(%q) = %+v, want none", payload, got)
		}
	}
}

func TestOpenScript(t *testing.T) {
	got := OpenScript(Target{ProjectID: "p1", WorkstreamID: "w1", SessionID: "s1", Kind: "waiting"})
	want := `window.dispatchEvent(new CustomEvent("homeshell:notification-opened",{detail:` +
		`{"projectId":"p1","workstreamId":"w1","sessionId":"s1","kind":"waiting"}}))`
	if got != want {
		t.Errorf("OpenScript = %s\nwant %s", got, want)
	}
	hostile := Target{ProjectID: `"}));alert(1);//</script>`}
	script := OpenScript(hostile)
	detail := strings.TrimSuffix(script[strings.Index(script, "{detail:")+len("{detail:"):], "}))")
	var decoded Target
	if err := json.Unmarshal([]byte(detail), &decoded); err != nil || decoded != hostile || strings.ContainsAny(script, "<>") {
		t.Errorf("OpenScript lets an id out of its string: %s", script)
	}
}

func TestRespond(t *testing.T) {
	target := Target{ProjectID: "p1", WorkstreamID: "w1", SessionID: "s1", Kind: "waiting"}
	tests := []struct {
		name        string
		action      Action
		terminalErr error
		wantCalls   []string
	}{
		{name: "a click on the notification shows the session", action: ActionShow, wantCalls: []string{"show"}},
		{name: "its button opens the terminal", action: ActionTerminal, wantCalls: []string{"terminal"}},
		{
			name:        "a terminal that will not open shows the session instead",
			action:      ActionTerminal,
			terminalErr: errors.New("no terminal emulator"),
			wantCalls:   []string{"terminal", "show"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			record := func(call string, err error) func(Target) error {
				return func(got Target) error {
					if got != target {
						t.Errorf("%s got %+v, want %+v", call, got, target)
					}
					calls = append(calls, call)
					return err
				}
			}
			show := record("show", nil)
			Respond(target, tt.action, record("terminal", tt.terminalErr), func(got Target) { _ = show(got) })
			if !slices.Equal(calls, tt.wantCalls) {
				t.Errorf("calls = %q, want %q", calls, tt.wantCalls)
			}
		})
	}
}

func TestIdentifierFor(t *testing.T) {
	if got := identifierFor(Target{ProjectID: "p", WorkstreamID: "w", SessionID: "s1", Kind: "waiting"}); got != "homeshell.p.w.s1.waiting" {
		t.Errorf("identifierFor = %q, want homeshell.p.w.s1.waiting", got)
	}
	if got := identifierFor(Target{}); got != "" {
		t.Errorf("identifierFor(no project) = %q, want empty", got)
	}
}

func TestSessionPrefixDoesNotMatchALongerSessionID(t *testing.T) {
	prefix := sessionPrefix(Target{ProjectID: "p", WorkstreamID: "w", SessionID: "s1"})
	if !strings.HasPrefix(identifierFor(Target{ProjectID: "p", WorkstreamID: "w", SessionID: "s1", Kind: "finished"}), prefix) {
		t.Errorf("prefix %q does not match its own session", prefix)
	}
	if strings.HasPrefix(identifierFor(Target{ProjectID: "p", WorkstreamID: "w", SessionID: "s10", Kind: "waiting"}), prefix) {
		t.Errorf("prefix %q matches session s10", prefix)
	}
}

func TestRunWithdraw(t *testing.T) {
	var withdrawn *Target
	var stderr bytes.Buffer
	status := Run([]string{"--withdraw", "--project", "p", "--workstream", "w", "--session", "s"}, Center{
		Post: func(Notification) error {
			t.Error("posted while withdrawing")
			return nil
		},
		Withdraw: func(target Target) error {
			withdrawn = &target
			return nil
		},
	}, &stderr)
	if status != StatusPosted {
		t.Errorf("status = %d (%s), want %d", status, stderr.String(), StatusPosted)
	}
	if want := (Target{ProjectID: "p", WorkstreamID: "w", SessionID: "s"}); withdrawn == nil || *withdrawn != want {
		t.Errorf("withdrew %+v, want %+v", withdrawn, want)
	}
}

func TestRunWithdrawUsage(t *testing.T) {
	for _, args := range [][]string{
		{"--withdraw", "--project", "p", "--workstream", "w"},
		{"--withdraw", "--project", "p", "--workstream", "w", "--session", "s", "--title", "x"},
	} {
		var stderr bytes.Buffer
		status := Run(args, Center{
			Post:     func(Notification) error { t.Error("posted"); return nil },
			Withdraw: func(Target) error { t.Error("withdrew"); return nil },
		}, &stderr)
		if status != StatusUsage || stderr.Len() == 0 {
			t.Errorf("Run(%q) = %d, stderr %q; want a usage error", args, status, stderr.String())
		}
	}
}

func TestRunWithdrawFailure(t *testing.T) {
	var stderr bytes.Buffer
	status := Run([]string{"--withdraw", "--project", "p", "--workstream", "w", "--session", "s"}, Center{
		Withdraw: func(Target) error { return errors.New("no bundle") },
	}, &stderr)
	if status != StatusFailed || !strings.Contains(stderr.String(), "no bundle") {
		t.Errorf("status = %d, stderr %q; want a failure naming the cause", status, stderr.String())
	}
}
