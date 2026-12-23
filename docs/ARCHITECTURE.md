# Architecture

How HomeShell is built today: its components, the processes that run, the state model, what is
persisted, and how session state is observed. Domain terms (project, workstream, session,
session state, …) are defined in [CONTEXT.md](../CONTEXT.md) and used here without redefinition.

## Principles

- **The daemon owns all state and domain logic.** Clients (web UI, desktop shell, CLI) render
  what the daemon sends. Aggregation, capability checks and git detection are derived once, in
  the daemon; a client that re-derives a domain fact is a bug.
- **Providers do everything that acts on a workstream or session.** Optional features are
  declared as capabilities; clients gate on capabilities, never on a provider's identity.
- **The core is provider-agnostic.** Provider and strategy names travel as opaque strings, and
  HomeShell runs with partial state when a provider is unavailable.
- **One normalized state model.** Every provider maps onto the states in `daemon/internal/domain`,
  the only place they are aggregated (see [State model](#state-model)).
- **Full state, never patches.** Clients replace what they hold; no merge logic exists outside
  the daemon (see [Pushing state to clients](#pushing-state-to-clients)).
- **Hand interaction off.** HomeShell embeds no terminal or editor; it opens the user's own.
- **Observe and adopt.** Sessions may start outside HomeShell, containers die, worktrees vanish;
  providers report what exists and the daemon reconciles, rather than trusting stored metadata.
- **The public HTTP API is the contract.** Daemon behavior is e2e-tested black-box against it
  (`webapp/apps/web-e2e/src/api`), so tests, CLI and UI survive a daemon rewrite.

## Components

| Path | Role |
|---|---|
| `daemon/cmd/homeshell` | The single `homeshell` binary: daemon (`serve`) and CLI verbs |
| `daemon/internal/cli` | One file per verb, self-registering into `cli.Dispatch` |
| `daemon/internal/api` | Public HTTP API: one file per endpoint, assembled by `api.Handler` |
| `daemon/internal/store` | In-memory projects, mutation serialization, change broadcast |
| `daemon/internal/domain` | State vocabulary, aggregation, the wire model |
| `daemon/internal/provider` | Provider contracts, `Registry`, `Service`, `Reconciler` |
| `daemon/internal/provider/{local,enclave}` | The Local System and Enclave session providers |
| `daemon/internal/provider/workstream` | Filesystem strategies behind the core workstream provider |
| `daemon/internal/provider/fake` | In-memory provider for `serve -demo` |
| `daemon/internal/detect` | Session state from a rendered terminal screen |
| `daemon/internal/hostbridge` | Spawning session bridges, reading their snapshots |
| `daemon/internal/sbridge` | The [session bridge](#session-bridge): `bridge` verb, protocol, client |
| `daemon/internal/persist`, `settings` | Data directory, `state.json`, `settings.json` |
| `daemon/internal/agentcatalog`, `agentspec`, `agentmodel` | Agent catalog, launch args, model lists |
| `daemon/internal/daemonstate`, `apiclient` | Discovery file and the CLI's HTTP client |
| `daemon/internal/notify` | Notifications: in-app hub and native delivery |
| `daemon/internal/updater` | Self-update |
| `daemon/internal/webui` | The web UI, embedded into the binary |
| `webapp/apps/web` | React UI, built into `daemon/internal/webui/dist` |
| `webapp/packages/{model,components}` | UI presentation model and component library |
| `webapp/apps/web-e2e` | Playwright suites: `src/api` (no browser) and `src/ui` |
| `desktop/` | `homeshell-desktop`, a native webview window (separate Go module) |
| `packaging/` | App icon, Linux `.desktop`, macOS app bundle |

## Process topology

```mermaid
flowchart LR
    subgraph Clients
        UI["Browser tab"]
        DESK["homeshell-desktop<br/>(webview)"]
        CLI["homeshell CLI verbs"]
    end

    subgraph Daemon["homeshell serve"]
        API["HTTP API + SSE"]
        STORE["Store"]
        PROV["Providers"]
    end

    UI -- "HTTP + SSE, cookie" --> API
    DESK -- "HTTP + SSE, cookie" --> API
    DESK -. "ensure-running" .-> CLI
    CLI -- "HTTP, bearer token" --> API
    CLI -. "reads daemon.json" .-> DSF[("daemon.json")]

    API --> STORE
    PROV --> STORE

    PROV -- "spawns, polls over<br/>unix socket" --> SB["Session bridge,<br/>homeshell bridge serve<br/>(one per session)"]
    SB -- "PTY" --> AGENT["Agent process<br/>(Local System)"]
    SB -- "PTY" --> ATTACH["enclave attach"]
    PROV -- "exec" --> ENC["enclave CLI"]
    ENC --> CONT["Enclave container<br/>(agent inside)"]
    ATTACH --> CONT
```

- **Daemon:** one per data directory, listening on loopback.
- **Clients:** short-lived CLI processes, browser tabs and the desktop window; none hold state.
- **Session bridges** run detached from the daemon (`hostbridge` `detachFromDaemon`), so agents
  keep running across a daemon restart and the daemon re-finds them by socket path.
  Why: a daemon update or crash must not kill the user's agents.
- **Enclave containers** are owned by Enclave; HomeShell drives them only through the `enclave`
  CLI (`daemon/internal/provider/enclave` `realCLI`).

## Daemon lifecycle

Entry point: `daemon/internal/cli/serve.go` `runServe`.

1. **Single instance.** Read the discovery file `daemon.json` and probe `GET /api/hello`; a live
   daemon for the same data directory makes startup fail, a stale file is overwritten.
2. **Bind.** A non-loopback address is refused unless explicitly allowed; whether the bind is
   public is read off the bound socket, not the flag.
3. **Token.** A fresh random API token per start (or a pinned one from the environment).
4. **Discovery file.** Address, PID, version and token go to `daemon.json` (mode `0600`,
   `daemon/internal/daemonstate`), removed on clean shutdown.
5. **State.** Load `state.json`, `agents.json` and `settings.json`; a corrupt file aborts start.
   Why: starting empty would silently overwrite the user's data on the next save.
6. **Providers.** Register the session providers that self-registered in `init()`, prune, then
   run one full reconcile before serving.
7. **Serve.** `/api/` is wrapped in a Host/Origin guard (`api` `guardLoopback`) and token auth
   (`api` `requireToken`: bearer header, or an HttpOnly cookie set on the served UI document).
8. **Shutdown** on SIGINT/SIGTERM: drain HTTP, stop provider background work, remove the
   discovery file. Session bridges are left running (see [Process topology](#process-topology)).

Flags, environment variables and the data directory location are in
[CONFIGURATION.md](CONFIGURATION.md); the endpoints in [API.md](API.md#endpoints).

## CLI and the client boundary

- Every verb is a peer in `daemon/internal/cli`; running the daemon is the explicit `serve` verb
  and bare `homeshell` prints usage. Dispatch is standard library only.
- **Client verbs reach the daemon only through `daemon.json` and the public HTTP API**
  (`apiclient.Discover`). They never import the daemon's domain packages; wire shapes are
  mirrored in `cli/snapshot.go`.
- Lifecycle verbs (`status`, `stop`, `ensure-running`) start from discovery: "is a daemon
  running, and where?" cannot be answered over that daemon's own API. `cli/discover.go`
  classifies it as running, stale or none.
- Only `ensure-running` starts a daemon (`cli/ensure.go` `ensureRunning`): it spawns a detached
  `homeshell serve` logging to `daemon.log` and prints the URL to load. It refuses to spawn over
  a stale file whose PID is still alive. Why: the old process may still hold the port.

## State model

All states are defined in [CONTEXT.md](../CONTEXT.md#states) and implemented in
`daemon/internal/domain`. Session state is observed and never persisted; only the structure the
user created, and when a session ended, survive a restart (see [Persistence](#persistence)).

### Session states

How a session moves between states, across providers. The live states inside the box are
derived by [agent detection](#agent-detection) on every poll, so any of them can follow any
other; only running → idle waits for the [hold](#agent-detection). A failed read gives `unknown`.

```mermaid
stateDiagram-v2
    [*] --> starting: create (placeholder)
    starting --> Live: created
    starting --> error: creation or restart failed

    state Live {
        idle
        running
        waiting
        unknown
    }

    Live --> stopped: stop, or terminal lost (Local System)
    Live --> done: container gone or exited (Enclave)
    Live --> error: container died at startup (Enclave)
    stopped --> Live: start (Local System)
    stopped --> starting: start = restart (Enclave)
    Live --> starting: restart (Enclave)
    done --> starting: restart (Enclave)
    error --> starting: restart (Enclave, created sessions only)

    starting --> [*]: remove
    Live --> [*]: remove
    stopped --> [*]: remove
    done --> [*]: remove
    error --> [*]: remove
```

- **Placeholders.** `provider.Service.CreateSession` adds a `starting` placeholder at once and
  creates in the background; `store.PromoteEphemeralSession` swaps in the real session, or
  `store.FailEphemeralSession` turns it into `error` with the provider's message.
  A failed placeholder is never retried or restarted; the user removes it.
- **First state.** A new Local System session starts `idle`, an Enclave one `running`.
  Sessions loaded from `state.json` read `idle` until the first reconcile replaces them.
- **A screen no rule matches.** Local System reports `idle`; Enclave keeps a live container
  `running`. Why: a running container with an unrecognized screen is still working.
- **Lost terminal.** Local System reports `stopped`, not `idle`, when it cannot bring the agent
  back (see [Local System sessions](#local-system-sessions)).
  Why: `idle` would offer prompts that can only fail.
- **Restart.** `provider/restart.go` `RestartSession` refuses a session already `starting`.
  Local System has no restart; its stop and start keep the same session.
- **`done` in the web UI.** Besides the daemon's `done`, the UI shows an `idle` session the user
  has not looked at since it finished as `done`. This overlay is presentation only
  (`webapp/apps/web/src/app/use-session-attention.ts`).

### Workstream lifecycle

Runtime state is the workstream's own lifecycle. Only the creation placeholder (and the
`serve -demo` sample data, `store/seed.go`) sets it;
every real workstream reports `unknown`, which defers to its sessions (see
[State aggregation](#state-aggregation)).

```mermaid
stateDiagram-v2
    [*] --> creating: create (placeholder)
    creating --> Workstream: directory ready, record promoted
    creating --> error: provider failed, or name or directory taken
    [*] --> Workstream: sessions found in an unclaimed directory (adopted)
    [*] --> Workstream: project added (default workstream, in place)

    state Workstream {
        [*] --> unknown
        unknown: runtime unknown, effective state = aggregate state
    }

    error --> [*]: remove
    creating --> Removed: remove (row only)
    Removed --> Workstream: creation finishes anyway
    Removed --> [*]: creation fails
    Workstream --> [*]: remove (forced if any session is busy)
    Workstream --> FolderMissing: worktree removed outside HomeShell, a session not terminal
    FolderMissing --> [*]: its sessions terminal (removed, files kept), or remove
    Workstream --> [*]: worktree removed outside HomeShell, every session terminal (files kept)
```

- **Default workstream.** Adding a project creates its `in-place` workstream directly, with no
  placeholder ([Core](PROVIDERS.md#core)).
- **Create.** `provider.Service.Create` validates, adds a placeholder (`creating-…` ID) and runs
  the workstream provider in the background, streaming progress into its status message.
  `store.PromoteWorkstream` replaces it with the real workstream (new ID, `PlaceholderID` links
  them).
- **Removing a placeholder still `creating`** removes only the row; the create runs on and its
  workstream appears when done (`store.PromoteWorkstream`). Why: a workstream that exists on disk
  but not in the daemon could never be removed.
- **Failed create.** The placeholder stays in `error` with the cause; it offers only removal and
  no longer reserves its name.
- **Adopt.** The reconciler makes up a workstream (`disc-…` ID) for sessions a provider reports
  in a directory no workstream claims (`provider/reconcile.go` `adoptedWorkstream`). A directory
  that is an untracked worktree is suggested instead, not adopted: its sessions are hidden on the
  suggestion and counted there, and a workstream adopted there earlier is dropped. One adopted
  in a directory that a workstream then works in is dropped too, and that workstream takes its
  sessions.
- **Remove.** `provider.Service.Remove` refuses while a session is busy unless forced, removes
  each session through its provider, then lets the workstream provider discard the directory.
  The workstream stays listed, holding its sessions, until its record is dropped at the end.
- **Vanish.** A core `worktree` workstream whose worktree git no longer lists, or whose folder
  is deleted, is removed like a Remove that keeps files once every session in it is terminal
  (`Service.retireVanished`). Until then it stays listed with its sessions, marked
  `FolderMissing`, for a later pass or the user's Remove. A pass finds it gone, never on a failed
  listing (which keeps the mark as it was), and starts the removal in the background once the
  pass has let go of the project, unless a removal of it is under way; a Remove arriving
  meanwhile waits for it. Why: HomeShell never stops a session on its own (a worktree moved with
  `git worktree move` vanishes too, its agent still at work); a workstream kept listed holds its
  folder's sessions, so none is adopted back.

### State aggregation

`domain.Project.Recompute` runs after every store mutation and derives every parent state.

```mermaid
flowchart TB
    AGG_W["Aggregate<br/>error > waiting > unknown > running<br/>> starting > idle > stopped;<br/>
        done only if all done; none = idle"]
    S1["session states"] --> AGG_W
    AGG_W --> WS["workstream state"]
    EFF_W{"runtime is error, creating,<br/>starting, stopping or stopped?"}
    RT["workstream runtime state"] --> EFF_W
    WS --> EFF_W
    EFF_W -- yes --> WE["workstream effective state = runtime"]
    EFF_W -- no --> WE2["workstream effective state = aggregate"]

    WS --> AGG_P["Aggregate (same rule)"]
    AGG_P --> PS["project state"]
    AGG_RT["AggregateRuntime<br/>error > creating > starting > stopping<br/>
        > running > stopped > unknown > idle"]
    RT --> AGG_RT
    AGG_RT --> PRT["project runtime state"]
    PS --> EFF_P["EffectiveState (same rule)"]
    PRT --> EFF_P
    EFF_P --> PE["project effective state"]
```

- Why `error` leads: a failed create is the one state that never resolves without the user.
- Why `starting` ranks below `running`: a live agent describes the workstream better than one
  still coming up.

## Pushing state to clients

- `store.Store` holds the projection behind one mutex; every mutation is serialized and ends by
  broadcasting the **full state** to subscribers (`broadcastLocked`). A subscriber that falls
  behind is dropped and reconnects.
- `GET /api/events` (`api/events.go` `eventsHandler`) subscribes before taking its snapshot,
  so no change is lost; a duplicate is harmless because every event is complete. It sends the
  snapshot on connect, then each change, heartbeats while idle, and fire-once notifications.
- The web UI stores whatever arrived last (`webapp/apps/web/src/app/use-daemon-state.ts`) and recreates the stream on
  close, so a restarted daemon is picked up with a fresh snapshot.
- Why SSE over WebSockets: push is one-way, it is plain HTTP with the same auth, and browsers
  reconnect it on their own.

## Providers and reconciliation

- Workstream providers and session providers ([CONTEXT.md](../CONTEXT.md#providers)) meet only
  at the working directory, which the daemon uses to match sessions to workstreams.
  `provider.Registry` holds both lists; capabilities are optional Go interfaces found by type
  assertion.
- `provider.Reconciler` (`provider/reconcile.go`) runs one full pass at startup, then on demand:
  providers that watch (`Watcher`) poll on their own loop and report changes, and the reconciler
  re-asks only the provider that changed.
- **Refresh.** Each pass asks a workstream provider that is a `Refresher` for each of its
  workstreams as it is now (the branch checked out in its folder); a name it gives that another
  workstream in the project has is not taken.
- **Matching.** Sessions group by working directory, symlinks resolved, so two paths to one
  directory match: existing workstreams take theirs, untracked worktrees hide theirs, other
  unclaimed directories get an adopted workstream, working in the directory as first reported. A
  session ID reported again supersedes the stored one wherever it was.
- **Untracked worktrees.** For a git project, each pass has every workstream provider that is a
  `FolderSurveyor` survey its folder listing: listed folders that no project and no workstream of
  any project holds (adopted ones aside) become the project's `untrackedWorktrees`.
  - **Cache.** The listing is cached per project (`listingCache`), so a pass costs no
    `git worktree list` while one is held, and it lists before taking the project's lock. Each
    refresh tick lists every git project anew, replaces the cache and re-projects when a listing
    differs from the one held (`Reconciler.foldersChanged`). Removing a workstream (once its
    files are gone) or a project drops the project's cached listing, so a deleted worktree is
    not suggested. Removing a workstream, adding an untracked worktree, and adding or removing a
    project have every project surveyed again as a tick does (`Reconciler.resurvey`, no session
    provider asked), so a folder kept, claimed or freed shows in each project sharing the
    repository. Adding an untracked worktree lists anew, replacing the cache, and adds only a
    folder that listing suggests (`Reconciler.untracked`, for `Service.AddUntrackedWorktree`).
  - **Freshness.** A workstream vanishes only from a listing begun after a pass first saw it; an
    older listing that misses it is dropped and listed anew. Why: a listing older than a
    worktree workstream does not name its worktree.
  - **Failed listing.** It keeps the last suggestions and their hidden sessions, except one whose
    folder a workstream took since, and vanishes nothing. Why: git not answering is no proof the
    worktrees are gone.
- **Retention.** A stored session nobody reported this pass survives only if its provider is
  registered and failed to report. Placeholders are always kept. Why: a transient provider error
  must not flush sessions, but a session nothing can confirm must not linger as a ghost.
- Per-project locks serialize passes; the store is re-read after discovery so concurrent creates
  survive.
- **Changes during a pass win.** A pass writes back with the read it started from, and
  `store.ReplaceProjection` keeps what changed in the store since (`keepChangesSinceRead`): a
  workstream or session changed meanwhile is taken from the store whole, one removed stays
  removed, one added stays, and a name the pass gave that another workstream now has is not
  taken. The next pass brings the kept entries up to date, but for `FolderMissing`, which only a
  pass finds, so the pass's stands. A suggestion for a folder a workstream was added or promoted
  in meanwhile is dropped, and its hidden sessions go to that workstream
  (`handOverTakenSuggestions`); a session the pass hides on a suggestion counts as listed, so one
  added meanwhile is not listed twice. Why: a rename, a dismissed message, a Work here, an Add or
  a removal made while the pass ran is newer than the pass's copy.

## Persistence

All files live in the data directory (`persist.DefaultDir`; [how it is chosen](CONFIGURATION.md#data-directory)).

| File | Owner | Holds |
|---|---|---|
| `state.json` | `persist` | Projects, workstreams, sessions (structure, end time), titles, launch configs |
| `settings.json` | `settings` | User settings and the startup log level |
| `agents.json` | `agentcatalog` | The agent catalog |
| `daemon.json` | `daemonstate` | Discovery record, including the API token (`0600`) |
| `local-provider.json` | `provider/local` | Local System sessions and their bridge sockets |
| `enclave-provider.json` | `provider/enclave` | Enclave and CLI sessions, containers, last titles, replacement marks |
| `workstreams/` | core workstream provider | Managed copy and worktree directories (default location) |
| `run/`, `enclave/run/` | `hostbridge` | [Session bridge](#session-bridge) sockets, on macOS |
| `daemon.log` | `cli/spawn.go` | Output of a daemon started by `ensure-running` |

- **Persisted** are the facts the user created: IDs, names, paths, providers, strategies,
  branches, working directories, provider data. **Never persisted:** session, runtime and
  effective states, previews, observation data, errors, open modes, actions, placeholders.
  Why: a persisted state would be a stale lie after a restart until the provider reports again.
- A session's `endedAt` is persisted too. Why: an end time cannot be re-observed. A restored
  session is an `idle` placeholder until its provider reports on it, and a projection that only
  carries it over is no report, so its persisted `endedAt` stands (`store.stampEndedAtLocked`).
- `state.json`, `settings.json`, `agents.json` and `enclave-provider.json` carry a schema
  version; `state.json` rejects any version but its own. They are written atomically: temp file,
  fsync, rename, fsync the directory (`persist.WriteFileAtomic`).
- A session's owning provider is persisted. Why: the reconciler keeps or drops a session by it,
  and any field it decides on must survive a restart.
- `persist.FileSaver` skips a write whose bytes are unchanged, so polling never rewrites the file.
  A failed write keeps the change in memory and is retried after the next reconcile.

## Agent detection

`daemon/internal/detect` implements detection ([CONTEXT.md](../CONTEXT.md#states)) as a pure
classifier: `detect.Detect` takes a snapshot (screen rows, OSC title, OSC progress) and returns
a state, whether it is confident, a title and a preview tail.

- **Rules** are Herdr's agent manifests, copied byte for byte into `detect/manifests/herdr` and
  pinned with hashes in `manifests.lock` (checked by `TestVendoredManifestProvenance`).
  `manifests/local` holds HomeShell's own overlays. All are embedded and validated at start.
- Only agents in `detect/agents.go` `runtimeScreenAgent` are detected from the screen; an agent
  with no rule set reads `unknown`.
- **Hold.** `detect.Hold` delays running → idle by 300 ms, unless the idle prompt or a blocker is
  visible or the poll interval is over 1 s. Why: a short pause mid-turn must not flap the session to idle.
- **Title.** `detect.CleanTitle` drops a leading status glyph and every control or bidi-control
  character from the OSC title. Why: the agent sets it, and it reaches terminals and notifications.
- Detection never yields `done`; providers decide that from the runtime (see
  [Session states](#session-states)). Why: a screen cannot tell "finished" from "awaiting the
  first prompt".
- Detection detail is published as the session's observation data, which is never persisted.

## Session bridge

Both session providers run each agent under a host-side session bridge
([CONTEXT.md](../CONTEXT.md#providers)), implemented in `daemon/internal/sbridge`. It holds
the agent's PTY and serves screen snapshots on a unix socket; the wire format is in
[PROTOCOL.md](../daemon/internal/sbridge/PROTOCOL.md).

- The bridge is the daemon's own executable, run as the hidden verb `homeshell bridge serve`
  (`daemon/internal/cli/bridge.go`, `bridgecli.Main`). On Linux it is started through
  `/proc/self/exe`. Why: there the bridge comes from the build that started it, even after an
  upgrade replaces the file.
- `hostbridge.Runtime` starts one detached `bridge serve` per session, sends input and stop,
  and builds the attach command (`homeshell bridge attach`) a terminal runs on open.
- Each provider's sockets live in a run directory picked from the directory the provider keeps
  its state in (`hostbridge` `runDirFor`):

  | Condition | Run directory |
  |---|---|
  | `XDG_RUNTIME_DIR` is set, on any system | `$XDG_RUNTIME_DIR/homeshell-<hash>/` |
  | unset, on macOS | `run/` in the state directory |
  | unset, elsewhere | `~/.local/state/homeshell-<hash>/` |

  - `<hash>` is a digest of the state directory. Why: daemons with different data directories
    must not answer for each other's sessions.
  - On macOS that is `run/` and `enclave/run/` in the data directory. Why: macOS has no runtime
    directory, and an app's files belong under `~/Library`. A data directory on a filesystem
    without unix sockets needs `XDG_RUNTIME_DIR`, and the error of a failed start says so.
- A socket file is named by a 12-hex digest of its session's target, with the exit record
  beside it under the same name (`socketName`). Why: no target is too long for a socket path.
- A bridge that an earlier version started keeps the socket it has, named `<target>.sock` in
  `homeshell-<hash>/` under `$XDG_RUNTIME_DIR` or `~/.local/state`. `Runtime.sock` uses that
  socket while a bridge listens on it. Why: live sessions carry on across an upgrade.
- Paths over the ~100-byte socket limit are dialed through a short alias in `/tmp`
  (`sbridge/proto` `DialContext`). Why `/tmp`: macOS's `TMPDIR` is itself too long.
- **Polling.** Every refresh interval (a provider setting) each provider reads one bounded snapshot
  per session over the socket (`sbridge.Dump`), in parallel (`provider.Fanout`) with a
  per-read budget. Why: one hung bridge must not stall the tick.
- **One terminal per session.** A second attach disconnects the first, so opening a session
  first looks for the terminal already attached. The bridge names that process in its snapshot
  (`terminal_pid`), and `terminal.Raise` brings its window forward by the process's controlling
  terminal. Only Terminal.app can be asked for a tab by its terminal, so elsewhere, and for a
  bridge started before it reported the process, a new window opens as before.
- Before resuming a session, `Runtime.LocateElsewhere` checks recorded socket paths for a
  bridge still serving it. Why: never run a second copy of a live agent.
- The bridge is Unix only, so on Windows HomeShell runs inside WSL ([Releases](DEV.md#releases)).

### Local System sessions

- The bridge runs the agent directly (`provider/local` `launchLocked`).
- If the bridge is gone, an agent with a resumable conversation is relaunched once; otherwise
  the session is `stopped` and marked gone.

### Enclave sessions

- `CreateSession` runs `enclave run --background`, records the session, then starts a bridge
  around `enclave attach <container>`. State, input and open all go through that bridge.
- The `enclave` CLI's JSON output is versioned; the provider refuses an Enclave too old for its
  contract (`provider/enclave/cli.go` `checkContract`), including one where `--pass-env +NAME`
  does not add to the configured list. The same `config --json` answer tells whether it has the
  image inbox (`image_inbox` reported), kept per binary like the verdict.
- An attached image goes in through `enclave img import`, and its path is typed through the bridge
  as raw input, without the Enter a prompt adds (`BridgeRuntime.SendRaw`); see
  [PROVIDERS.md](PROVIDERS.md#eclipse-enclave).
- A session's environment variables go in as `--pass-env +NAME`, never as a list. Why: a list
  replaces the user's configured `pass_env`, and Enclave's `no_api_key` and ephemeral gates apply
  only to configured entries.
- **Recovery.** The container outlives its bridge. When a bridge stops serving, recovery runs in
  the background with backoff: reattach to a running container, `done` for one that is gone or
  exited, `error` for one that died right after starting.
- **Lifecycle guard.** Each session has its own lock and revision, so a late poll cannot revive,
  reattach or relaunch a session that was stopped, removed or restarted meanwhile.
- **Restart under a new name** (a fresh restart of an unnamed container,
  [Eclipse Enclave](PROVIDERS.md#eclipse-enclave)). The new record is
  saved marked as replacing the old one (`ReplacingFrom`); the restart's end swaps the records in one
  step, and a daemon that finds the mark on load completes the swap
  (`provider/enclave/restart.go` `completeReplacements`). Cancelled, as by a shutdown, the restart
  stops the new container, so the session is left to end and be continued.
- **Outdated settings.** Every 30 s (`provider/enclave/drift.go`) the provider compares each
  session's options with what Enclave's config now resolves. `allow_domains` is skipped while both
  allow all network: unrestricted mode has no allowlist for it to change.
- **Sandbox settings** come from Enclave's config and features, cached briefly
  (`provider/enclave/sandbox.go`); HomeShell passes them through.
- **Ownership.** A container belongs to the project that owns its folder, the project's or a
  workstream's; only when no project does, to the project Enclave resolved it to
  (`provider/enclave/enclave.go` `ownsContainerIn`). Folders match with symlinks resolved, each
  resolution remembered until the next check. Why: Enclave and git report a folder by its real
  path, and a project may be added by another.
- **CLI sessions.** The same check adopts sessions started with the `enclave` CLI
  (`provider/enclave/adopt.go` `adoptListed`); the flowchart below shows which:
  - a background one gets a bridge around `enclave attach` and is HomeShell's own from then on;
  - a foreground one runs in the user's terminal: a bridgeless record (`Foreground`) whose state
    comes from the check, `done` once a successful listing of its project no longer has it;
  - an ended one listed running again is adopted again, unless its old bridge still answers at a
    socket this daemon no longer uses (as in recovery);
  - an `hs-` session name this daemon has no record of is another daemon's;
  - only containers of a tool profile Enclave lists (`enclave tools`), agents and IDEs alike, are
    adopted; the profiles are listed only when a check finds a running container without a
    record and without an `hs-` session name, at most once per check;
  - two daemons whose projects cover one folder may both attach one (GAP 10 in
    `provider/enclave/gaps.go`).
- **Changed while listed.** Every write of a record bumps its generation, which the check takes
  before it lists. A record written since wins over the listing, for adoption, ending foreground
  sessions and drift alike. Why: the listing may predate a start, stop, restart or removal.
- **Failed adoption.** A bridge that cannot attach leaves the container running and unrecorded,
  for the next check to try again.

```mermaid
flowchart TD
    L["container in a project's enclave ps listing"] --> U{"status running?"}
    U -->|no| S["skip"]
    U -->|yes| O{"in a folder the project owns, or in no<br/>project's folder and Enclave's project is it?"}
    O -->|no| S
    O -->|yes| R{"recorded by this daemon?"}
    R -->|live| S
    R -->|ended| C
    R -->|no| I{"tool profile enclave tools lists<br/>and no hs- session name?"}
    I -->|no| S
    I -->|yes| C{"record changed since the listing,<br/>or restarting? (under its lock)"}
    C -->|yes| S
    C -->|"no, background"| AT["record and attach a bridge"]
    C -->|"no, foreground"| FG["record as foreground,<br/>no bridge"]
```

## Desktop shell

`homeshell-desktop` (`desktop/`) is a thin native window over the daemon-served UI.

1. Opens a system webview (WebKitGTK, WKWebView) showing a starting page.
2. Runs `homeshell ensure-running --json` (`desktop/internal/launch` `ResolveURL`), preferring
   the binary next to its own executable, and passes on any data directory and address set in
   its environment.
3. Navigates to the returned loopback URL; failures render into the window.

- It bundles no UI assets. Why: the daemon sets the auth cookie on the document it serves, so
  the webview authenticates exactly like a browser.
- The daemon it starts is detached; closing the window leaves the daemon running.
  Why: the daemon may be serving other clients.
- The shell never reads the discovery file or the token, so no secret passes through it.
- [Page zoom](CONFIGURATION.md#desktop-app-zoom) (`desktop/internal/zoom`, wired in
  `setUpZoom`): an injected script turns zoom input into calls to a bound Go function, which sets
  the webview's native zoom and saves it. Why: a bare system webview has no zoom shortcuts; native
  zoom scales like a browser's and keeps pointer coordinates right.
- On Linux (WebKitGTK), pasting image data, such as a screenshot, doesn't attach it; the row says
  so and points to a copied image file, dropping it on the row, or the Attach image button, which
  work. Why: WebKitGTK reports pasted image data as type `Files` but hands the page no file, and has
  no `navigator.clipboard.read()` to fetch it instead; a copied file it does hand over.
- On macOS, `desktop/internal/filepanel` gives the WKWebView a UI delegate that opens the file
  chooser for a file input. Why: the webview holds that delegate weakly and `webview_go` keeps
  no reference to its own, so without this a file input does nothing.
- It is a separate Go module (`desktop/go.mod`). Why: the webview needs CGO, and the daemon stays
  CGO-free so it cross-compiles and self-updates as one static binary.

### macOS menu bar

`desktop/internal/appmenu` `Install` gives the shell the app, Edit, View and Window menus with
their standard shortcuts. Why: the webview library creates no menu, and AppKit dispatches
shortcuts such as Cmd+Q and Cmd+C only through menu items.

- Quit ends the webview's run loop rather than calling `exit()`, so the shell shuts down the same
  way as when its window closes. That holds for the menu item and for the quit Apple event, which
  the Dock menu, logout and AppleScript send.
- The menu bar and Dock take their name and icon from `HomeShell.app`
  ([Releases](DEV.md#releases)), so a bare `homeshell-desktop` shows neither.

### macOS notifications

A daemon running from `HomeShell.app` posts native notifications through the shell beside it.
Why: macOS gives a notification to the app bundle of the executable that posts it, and the
daemon is a helper with no bundle of its own.

```mermaid
sequenceDiagram
    participant D as Daemon (homeshell)
    participant N as homeshell-desktop notify
    participant M as macOS
    participant S as Running shell
    participant P as Page
    D->>N: notify --title --body --sound, and the session
    N->>M: may HomeShell notify? (asks the user once)
    alt allowed
        N->>M: post as org.eclipse.homeshell
        N-->>D: exit 0
    else turned off
        N-->>D: exit 3, nothing shown
    else cannot post
        N-->>D: another status
        D->>M: osascript display notification
    end
    alt the user clicked the notification
        M->>S: clicked
        S->>P: homeshell:notification-opened
        P->>P: go to the session
    else the user clicked Open Terminal
        M->>S: button clicked
        S->>D: homeshell session open
    end
    opt the user attends to the session
        P->>D: viewed, or another action on the session
        D->>N: notify --withdraw, and the session
        N->>M: remove the session's notifications
    end
```

- `daemon/internal/notify` `appNotifier` finds the shell: the daemon's own executable must sit
  in `<name>.app/Contents/MacOS` next to `homeshell-desktop`. Any other daemon uses `osascript`.
- `desktop/internal/notification` `Run` is the `notify` command and `Post` talks to the
  notification center. The command opens no window and exits once macOS has the notification.
- Status 3 means the user turned HomeShell's notifications off, and the daemon then posts
  nothing. Why: `osascript` would show the notification anyway, under another app's name.
- The shell's code signature must carry the bundle identifier, or macOS refuses the request
  without asking the user. `packaging/macos/build-app.sh` signs the bundle for that
  ([Releases](DEV.md#releases)).
- `notification.Install` makes the running shell answer for the app's notifications. It shows
  them while HomeShell is frontmost too. Why: macOS otherwise only lists them in Notification
  Center, where a session that needs input goes unnoticed.
- A notification about a session carries its project, workstream, and session IDs and its kind.
  On a click, the running shell dispatches the window event `homeshell:notification-opened`
  with those as its detail, and the page goes where a click on the same toast would
  (`useOpenedNotification` in `webapp/apps/web`). Why an event: the shell holds no API token,
  so it cannot ask the daemon to tell the page.
- A notification about a session has an Open Terminal button. The running shell answers it
  with `homeshell session open` (`desktop/internal/launch` `OpenTerminal`), which opens the
  session's terminal as the row's Open action does, and HomeShell stays in the background.
  Why the CLI and not the page: it works whatever the page is showing.
- When the terminal will not open, HomeShell comes forward on the session instead
  (`notification.Respond`), where Open says why.
- A click that has to launch HomeShell only opens it: the event has no page to go to yet.
- A notification about a session has the identifier
  `homeshell.<project>.<workstream>.<session>.<kind>` (`notification` `identifierFor`), so a new
  one replaces the last of its kind for that session. Why: an agent that stops and starts again
  would otherwise stack them up in Notification Center.
- The daemon withdraws a session's notifications once the user attends to the session
  (`notify` `Monitor.Attended`): any successful action on it through the API, `POST {s}/viewed`
  (which the page sends when a row expands and on a notification click), opening its shell or a
  link it declares, and its leaving `waiting` for longer than the quiet period. A session that
  goes away has its notifications withdrawn too. Why the quiet period: a quick return to
  `waiting` posts nothing, so withdrawing at once would leave a waiting agent unannounced.
  A notification due within the quiet period, such as the session finishing, withdraws first.
- `homeshell-desktop notify --withdraw` removes the delivered notifications whose identifier
  starts with the session's, and needs no permission. `DesktopNotifier` runs it at most once
  between a session's notifications, and in order with that session's posts, so a withdrawal
  never takes away a newer notification. One that `osascript` posted cannot be withdrawn.

## Self-update

A standalone release build replaces its own binary with the newest build of the
[release channel](../CONTEXT.md#releases) it was published on. The channel is stamped at build
time (`main.channel`).

| Channel | `latest` file holds | Files under |
|---|---|---|
| `rolling` | the commit of the newest push to `main` | `rolling/` |
| `stable` | the newest release version (never a pre-release) | `releases/<version>/` |

```mermaid
sequenceDiagram
    participant UI as Web UI
    participant D as Daemon (old binary)
    participant DL as download.eclipse.org
    participant N as Daemon (new binary)

    UI->>D: POST /api/update
    D->>DL: <channel>/latest, checksums.txt
    D->>DL: homeshell-<os>-<arch>.tar.gz
    DL-->>D: archive
    D->>DL: <channel>/latest unchanged?
    D->>D: verify checksum, swap binary in place
    D-->>UI: {"updated": true, "version": …}
    D->>N: re-exec (same PID, new token)
    UI->>N: event stream reconnects
    N-->>UI: 401, re-issues the cookie
    UI->>N: event stream reconnects
    N-->>UI: full-state snapshot
    UI->>N: GET /api/version
```

- The base is `https://download.eclipse.org/enclave/homeshell`; the release workflows publish
  there ([Releases](DEV.md#releases)).
- Only the `homeshell-<os>-<arch>.tar.gz` archives (Linux, macOS; amd64, arm64) carry a channel.
  The `.deb`, `.rpm`, macOS app and source builds have none and never update themselves: they
  report no update, and `POST /api/update` answers `503`. Why: a package manager or the app
  bundle owns those files.
- An update is offered when a rolling build's commit differs from `rolling/latest`, or a stable
  build's version sorts below `releases/latest`. A newer stable build (installed by hand, or a
  pre-release) is never downgraded.
- The archive is hashed while its `homeshell` entry streams to a temp file beside the
  executable; only a matching checksum, with `latest` unchanged before and after, renames it
  into place. Any failure leaves the running binary untouched.
- The updater never elevates privileges. An executable this user cannot replace answers `409`
  with the manual download, verify and `sudo install` commands.
- Entry points: `api/update.go` `updateHandler` (also behind `homeshell update`) and
  `updater.Service.Apply`; the download and swap are `updater` `Install`, the re-exec
  `execReplace`.
- The UI side is `webapp/apps/web/src/app/use-daemon-version.ts` and `use-daemon-state.ts` in the
  same directory.
