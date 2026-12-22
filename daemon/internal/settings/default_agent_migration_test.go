package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// Before v3 a stored "claude" was the shipped default, never applied; it becomes
// the new default, "" (the provider's own default). A choice of another agent,
// or "claude" saved by v3, is the user's and stays.
func TestDefaultAgentMigration(t *testing.T) {
	for _, tt := range []struct {
		version    int
		agent      string
		want       string
		wantRecent bool
	}{
		{version: 1, agent: `{"value":"claude"}`, want: ""},
		{version: 2, agent: `{"value":"claude","useLastUsed":true,"lastUsed":"enclave/theia"}`, want: "", wantRecent: true},
		{version: 2, agent: `{"value":"codex"}`, want: "codex"},
		{version: 2, agent: `{"value":"enclave/theia-next"}`, want: "enclave/theia-next"},
		{version: 3, agent: `{"value":"claude"}`, want: "claude"},
		{version: 2, agent: ``, want: ""},
	} {
		t.Run(fmt.Sprintf("v%d-%s", tt.version, tt.agent), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			sessions := `"previewLines":7`
			if tt.agent != "" {
				sessions = `"defaultAgent":` + tt.agent + `,` + sessions
			}
			input := fmt.Sprintf(`{"schemaVersion":%d,"settings":{"sessions":{%s}}}`, tt.version, sessions)
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			store, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			got := store.Get().Sessions
			if got.DefaultAgent.Value != tt.want || got.PreviewLines != 7 {
				t.Errorf("sessions = %+v, want defaultAgent value %q", got, tt.want)
			}
			// What Last used remembers is kept: only the fixed value was the old default.
			if recent := got.DefaultAgent.LastUsed != nil && *got.DefaultAgent.LastUsed == "enclave/theia"; recent != tt.wantRecent {
				t.Errorf("lastUsed = %v, want it kept: %v", got.DefaultAgent.LastUsed, tt.wantRecent)
			}
		})
	}
}
