package provider

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/eclipsesource/homeshell/daemon/internal/domain"
	"github.com/eclipsesource/homeshell/daemon/internal/store"
)

// defaultingStub is a session provider whose own configuration names a default
// session option, and which may name its options without building forms.
type defaultingStub struct {
	stubSessionProvider
	defaultID string
	// refs records the WorkstreamRef each DefaultSessionOption call was given.
	refs []WorkstreamRef
}

func (s *defaultingStub) DefaultSessionOption(_ context.Context, ref WorkstreamRef) string {
	s.refs = append(s.refs, ref)
	return s.defaultID
}

// listingStub names its session options itself, differently from its schemas, so
// a test can tell which of the two the service read.
type listingStub struct {
	stubSessionProvider
	listed []SessionOption
}

func (s *listingStub) SessionOptions(context.Context) ([]SessionOption, error) {
	return s.listed, nil
}

func sessionOptionsService(t *testing.T, providers ...SessionProvider) *Service {
	t.Helper()
	st := store.NewTestStore(t, []domain.Project{{
		ID: "p1", Name: "p1", Path: t.TempDir(),
		Workstreams: []domain.Workstream{{ID: "ws-1", Name: "ws", Provider: "core", WorkingDir: t.TempDir()}},
	}})
	reg := NewRegistry()
	for _, p := range providers {
		if err := reg.RegisterSessionProvider(p); err != nil {
			t.Fatalf("registering %s: %v", p.ID(), err)
		}
	}
	return NewService(st, reg, 0)
}

var twoTools = []SessionSchemaOption{{ID: "claude", Label: "Claude"}, {ID: "theia", Label: "Theia IDE"}}

// A provider's own default reaches the create form only when it is one of the
// options the form offers.
func TestSessionSchemasForCarryTheProviderDefault(t *testing.T) {
	tests := []struct {
		name      string
		defaultID string
		want      string
	}{
		{name: "offered", defaultID: "theia", want: "theia"},
		{name: "none configured", defaultID: "", want: ""},
		{name: "not offered", defaultID: "gemini", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stub := &defaultingStub{
				stubSessionProvider: stubSessionProvider{id: "enclave", label: "Enclave", available: true, sessionSchemas: twoTools},
				defaultID:           tt.defaultID,
			}
			svc := sessionOptionsService(t, stub)
			ref := WorkstreamRef{ProjectID: "p1", WorkstreamID: "ws-1"}
			groups, err := svc.SessionSchemasFor(context.Background(), ref)
			if err != nil {
				t.Fatalf("SessionSchemasFor: %v", err)
			}
			if len(groups) != 1 || groups[0].DefaultOptionID != tt.want {
				t.Errorf("groups = %+v, want defaultOptionId %q", groups, tt.want)
			}
			if !slices.Equal(stub.refs, []WorkstreamRef{ref}) {
				t.Errorf("asked for refs %v, want the workstream's", stub.refs)
			}
		})
	}
}

// waitingStub builds its schemas only once it has been asked for its default, as
// the two run side by side; asked one after the other, the schemas would wait forever.
type waitingStub struct {
	stubSessionProvider
	asked chan struct{}
}

func (s *waitingStub) DefaultSessionOption(context.Context, WorkstreamRef) string {
	close(s.asked)
	return "theia"
}

func (s *waitingStub) SessionSchemas(ctx context.Context, ref WorkstreamRef) ([]SessionSchemaOption, error) {
	select {
	case <-s.asked:
	case <-time.After(5 * time.Second):
		return nil, context.DeadlineExceeded
	}
	return s.stubSessionProvider.SessionSchemas(ctx, ref)
}

// The provider's default is asked for while its schemas are built, not after, so the
// form waits on the slower of the two rather than on both.
func TestSessionSchemasForAskTheDefaultAlongsideTheSchemas(t *testing.T) {
	stub := &waitingStub{
		stubSessionProvider: stubSessionProvider{id: "enclave", label: "Enclave", available: true, sessionSchemas: twoTools},
		asked:               make(chan struct{}),
	}
	svc := sessionOptionsService(t, stub)
	groups, err := svc.SessionSchemasFor(context.Background(), WorkstreamRef{ProjectID: "p1", WorkstreamID: "ws-1"})
	if err != nil {
		t.Fatalf("SessionSchemasFor: %v", err)
	}
	if len(groups) != 1 || groups[0].DefaultOptionID != "theia" {
		t.Errorf("groups = %+v, want the schemas with defaultOptionId theia", groups)
	}
}

// A provider without a default of its own carries none.
func TestSessionSchemasForWithoutAProviderDefault(t *testing.T) {
	svc := sessionOptionsService(t, &stubSessionProvider{id: "local", label: "Local", available: true, sessionSchemas: twoTools})
	groups, err := svc.SessionSchemasFor(context.Background(), WorkstreamRef{ProjectID: "p1", WorkstreamID: "ws-1"})
	if err != nil {
		t.Fatalf("SessionSchemasFor: %v", err)
	}
	if len(groups) != 1 || groups[0].DefaultOptionID != "" {
		t.Errorf("groups = %+v, want no default", groups)
	}
}

// Session options list every available provider's options: through the provider's
// own lister when it has one, from its schemas otherwise, with the default its
// configuration names outside any workstream, and whether each is an extension.
func TestSessionOptions(t *testing.T) {
	enclave := &defaultingStub{
		stubSessionProvider: stubSessionProvider{id: "enclave", label: "Eclipse Enclave", available: true, sessionSchemas: twoTools},
		defaultID:           "theia",
	}
	local := &listingStub{
		stubSessionProvider: stubSessionProvider{id: "local", label: "Local", available: true, sessionSchemas: twoTools},
		listed:              []SessionOption{{ID: "codex", Label: "Codex"}},
	}
	offline := &stubSessionProvider{id: "offline", label: "Offline", available: false, sessionSchemas: twoTools}
	empty := &stubSessionProvider{id: "empty", label: "Empty", available: true}
	extended := &stubSessionProvider{id: "extended", label: "Extended", available: true,
		sessionSchemas: []SessionSchemaOption{{ID: "antigravity", Label: "Antigravity", Extension: true, Origin: "acme/tools"}}}
	svc := sessionOptionsService(t, local, enclave, offline, empty, extended)

	got := svc.SessionOptions(context.Background())
	want := []SessionProviderOptions{
		{ProviderID: "local", Label: "Local", Options: []SessionOption{{ID: "codex", Label: "Codex"}}},
		{
			ProviderID: "enclave", Label: "Eclipse Enclave", DefaultOptionID: "theia",
			Options: []SessionOption{{ID: "claude", Label: "Claude"}, {ID: "theia", Label: "Theia IDE"}},
		},
		{ProviderID: "extended", Label: "Extended", Options: []SessionOption{{ID: "antigravity", Label: "Antigravity", Extension: true, Origin: "acme/tools"}}},
	}
	if len(got) != len(want) {
		t.Fatalf("SessionOptions = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i].ProviderID != want[i].ProviderID || got[i].Label != want[i].Label ||
			got[i].DefaultOptionID != want[i].DefaultOptionID || !slices.Equal(got[i].Options, want[i].Options) {
			t.Errorf("SessionOptions[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if !slices.Equal(enclave.refs, []WorkstreamRef{{}}) {
		t.Errorf("default asked for refs %v, want only the empty one", enclave.refs)
	}
}
