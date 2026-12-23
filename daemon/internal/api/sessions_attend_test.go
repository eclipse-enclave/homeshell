// Copyright (C) 2026 EclipseSource GmbH and others.
//
// This program and the accompanying materials are made available under the
// terms of the MIT License, which is available in the project root.
//
// SPDX-License-Identifier: MIT

package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/eclipsesource/homeshell/daemon/internal/domain"
	"github.com/eclipsesource/homeshell/daemon/internal/notify"
	"github.com/eclipsesource/homeshell/daemon/internal/provider"
	"github.com/eclipsesource/homeshell/daemon/internal/provider/fake"
	"github.com/eclipsesource/homeshell/daemon/internal/store"
)

// attendRecorder collects the sessions the API reports attention to.
type attendRecorder struct {
	mu   sync.Mutex
	refs []provider.SessionRef
}

func (r *attendRecorder) attend(ref provider.SessionRef) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.refs = append(r.refs, ref)
}

func (r *attendRecorder) take() []provider.SessionRef {
	r.mu.Lock()
	defer r.mu.Unlock()
	refs := r.refs
	r.refs = nil
	return refs
}

func newAttendingHandler(t *testing.T) (http.Handler, *store.Store, *attendRecorder) {
	t.Helper()
	st := store.NewTestStore(t, []domain.Project{{
		ID: "proj-test", Name: "test", Path: t.TempDir(), GitBacked: true,
		Workstreams: []domain.Workstream{},
	}})
	reg := provider.NewRegistry()
	registerFakeBothRoles(t, reg, fake.Config{})
	svc := provider.NewService(st, reg, 0)
	svc.Reconcile(context.Background())
	recorder := &attendRecorder{}
	h := handlerForTest(Deps{
		Version: "test", Store: st, Heartbeat: time.Minute, Providers: svc, Notifications: notify.NewHub(),
		Attend: recorder.attend,
	})
	return h, st, recorder
}

func TestSessionActionsReportAttention(t *testing.T) {
	h, st, recorder := newAttendingHandler(t)
	ws := createTestWorkstream(t, h)
	sess := createTestSession(t, h, st, ws.ID)
	base := "/api/projects/proj-test/workstreams/" + ws.ID + "/sessions/" + sess.ID
	ref := provider.SessionRef{ProjectID: "proj-test", WorkstreamID: ws.ID, SessionID: sess.ID}
	recorder.take()

	for _, step := range []struct{ method, path, body string }{
		{http.MethodPost, base + "/start", ""},
		{http.MethodPost, base + "/prompt", `{"text":"run tests"}`},
		{http.MethodPost, base + "/key", `{"key":"enter"}`},
		{http.MethodPost, base + "/viewed", ""},
		{http.MethodPatch, base, `{"title":"Renamed"}`},
		{http.MethodDelete, base + "/title", ""},
		{http.MethodPost, base + "/stop", ""},
		{http.MethodPost, base + "/restart", ""},
		{http.MethodDelete, base, ""},
	} {
		rec := do(t, h, step.method, step.path, step.body)
		if rec.Code/100 != 2 {
			t.Fatalf("%s %s = %d (%s)", step.method, step.path, rec.Code, rec.Body.String())
		}
		if got := recorder.take(); !slices.Equal(got, []provider.SessionRef{ref}) {
			t.Errorf("%s %s reported attention to %v, want the session", step.method, step.path, got)
		}
	}
}

func TestFailedSessionActionReportsNothing(t *testing.T) {
	h, _, recorder := newAttendingHandler(t)
	ws := createTestWorkstream(t, h)
	recorder.take()
	base := "/api/projects/proj-test/workstreams/" + ws.ID + "/sessions/nope"
	for _, path := range []string{base + "/stop", base + "/viewed"} {
		if rec := do(t, h, http.MethodPost, path, ""); rec.Code != http.StatusNotFound {
			t.Errorf("POST %s = %d, want 404", path, rec.Code)
		}
	}
	if got := recorder.take(); len(got) != 0 {
		t.Errorf("reported attention to %v, want nothing", got)
	}
}

func TestOpeningASessionsShellReportsAttention(t *testing.T) {
	h, st, recorder := newAttendingHandler(t)
	ws := createTestWorkstream(t, h)
	sess := createTestSession(t, h, st, ws.ID)
	base := "/api/projects/proj-test/workstreams/" + ws.ID
	if rec := do(t, h, http.MethodPost, base+"/sessions/"+sess.ID+"/start", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("start = %d (%s)", rec.Code, rec.Body.String())
	}
	recorder.take()

	rec := do(t, h, http.MethodPost, base+"/open-with", `{"mode":"`+domain.SessionShellModeFor(sess.ID)+`"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("open-with = %d (%s)", rec.Code, rec.Body.String())
	}
	want := []provider.SessionRef{{ProjectID: "proj-test", WorkstreamID: ws.ID, SessionID: sess.ID}}
	if got := recorder.take(); !slices.Equal(got, want) {
		t.Errorf("reported attention to %v, want the session", got)
	}
}

func TestAttendingLeavesTheResponseControllerWorking(t *testing.T) {
	var flushErr error
	handler := attending(Deps{}, func(writer http.ResponseWriter, _ *http.Request) {
		flushErr = http.NewResponseController(writer).Flush()
	})
	recorder := httptest.NewRecorder()
	handler(recorder, httptest.NewRequest(http.MethodPost, "/", nil))
	if flushErr != nil {
		t.Errorf("flush through attending = %v, want it to reach the writer", flushErr)
	}
	if !recorder.Flushed {
		t.Error("the writer was not flushed")
	}
}

func TestAttachingAnImageReportsAttention(t *testing.T) {
	h, st, recorder := newAttendingHandler(t)
	ws := createTestWorkstream(t, h)
	sess := createTestSession(t, h, st, ws.ID)
	path := "/api/projects/proj-test/workstreams/" + ws.ID + "/sessions/" + sess.ID + "/image"
	recorder.take()

	if rec := postImage(t, h, path, "image/gif", []byte("GIF89a")); rec.Code != http.StatusBadRequest {
		t.Fatalf("a refused image = %d (%s), want 400", rec.Code, rec.Body.String())
	}
	if got := recorder.take(); len(got) != 0 {
		t.Errorf("a refused image reported attention to %v, want nothing", got)
	}
	if rec := postImage(t, h, path, "image/png", []byte("\x89PNG\r\n\x1a\nrest")); rec.Code != http.StatusOK {
		t.Fatalf("image = %d (%s)", rec.Code, rec.Body.String())
	}
	want := []provider.SessionRef{{ProjectID: "proj-test", WorkstreamID: ws.ID, SessionID: sess.ID}}
	if got := recorder.take(); !slices.Equal(got, want) {
		t.Errorf("reported attention to %v, want the session", got)
	}
}
