package enclave

import (
	"slices"

	"github.com/eclipsesource/homeshell/daemon/internal/domain"
)

// IDE sessions: a container of an IDE tool profile (ideTools) runs no agent —
// its entrypoint is `sleep infinity` — and is there for the host IDE Enclave
// attaches to it and opens as it starts the container.

// ideTools are the tool profiles of IDE containers.
var ideTools = []string{"theia", "theia-next"}

// foregroundIDECapabilities are a live IDE session's started in a terminal: a
// foreground session's, but a take-over has no conversation to continue, only
// the container to start again.
var foregroundIDECapabilities = func() domain.SessionCapabilities {
	capabilities := foregroundCapabilities
	capabilities.TakeOverWarning = "This ends the session in its terminal and starts it again in HomeShell."
	return capabilities
}()

// isIDETool reports whether tool is an IDE profile.
func isIDETool(tool string) bool {
	return slices.Contains(ideTools, tool)
}
