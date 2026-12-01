package enclave

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/eclipsesource/homeshell/daemon/internal/domain"
	"github.com/eclipsesource/homeshell/daemon/internal/provider"
)

// IDE sessions: a container of an IDE tool profile (ideTools) runs no agent —
// its entrypoint is `sleep infinity` — and is there for the host IDE Enclave
// attaches to it. Enclave opens that IDE as it starts the container; once its
// window is closed, opening the session opens it again, with `enclave <tool>
// <container>`, instead of a terminal attached to a process that prints nothing.

// ideTools are the tool profiles of IDE containers.
var ideTools = []string{"theia", "theia-next"}

// opensInIDE is SessionCapabilities.OpensIn for a session that opens in its IDE.
const opensInIDE = "ide"

// ideCapabilities are an IDE session's started in the background, shared by
// every one of them and never mutated. Not live: the container runs no agent,
// so there is no screen worth showing and nothing to send text to.
var ideCapabilities = domain.SessionCapabilities{OpensIn: opensInIDE}

// foregroundIDECapabilities are a live IDE session's started in a terminal: a
// foreground session's, opening in the IDE. A take-over has no conversation to
// continue, only the container to start again.
var foregroundIDECapabilities = func() domain.SessionCapabilities {
	capabilities := foregroundCapabilities
	capabilities.OpensIn = opensInIDE
	capabilities.TakeOverWarning = "This ends the session in its terminal and starts it again in HomeShell."
	return capabilities
}()

// refuseIDEInput refuses text and keys for an IDE session, whose container
// runs `sleep infinity` rather than an agent that would read them.
func refuseIDEInput(record bridgeRecord) error {
	if isIDETool(record.Container.Tool) {
		return provider.ErrCapabilityUnsupported
	}
	return nil
}

// isIDETool reports whether tool is an IDE profile, whose sessions open in the
// host IDE.
func isIDETool(tool string) bool {
	return slices.Contains(ideTools, tool)
}

// openIDE opens the host IDE on the session's container. The project is checked
// first, so another project's session is unknown whatever its state. Only a live
// session has a container to open it on; a session without a bridge (started in a
// terminal) has one all the same.
func (p *Provider) openIDE(ctx context.Context, ref provider.SessionRef, record bridgeRecord) (provider.OpenResult, error) {
	if err := p.checkProject(ref, record); err != nil {
		return provider.OpenResult{}, err
	}
	if _, err := p.liveBridgeRecord(ref.SessionID); err != nil && !errors.Is(err, provider.ErrCapabilityUnsupported) {
		return provider.OpenResult{}, err
	}
	ide, container := record.Container.Tool, record.Container.Name
	if err := p.cli.OpenIDE(ctx, record.Container.Directory, ide, container); err != nil {
		return provider.OpenResult{}, fmt.Errorf("open the %s IDE: %w", ide, err)
	}
	return provider.OpenResult{Mode: "ide", Data: marshalJSON(map[string]string{
		"target": "ide", "ide": ide, "container": container,
	})}, nil
}
