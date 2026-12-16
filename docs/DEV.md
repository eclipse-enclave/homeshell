# Developer guide

How to build, run, test and release HomeShell. What the parts are and how they fit together is
in [ARCHITECTURE.md](ARCHITECTURE.md); domain terms are in [CONTEXT.md](../CONTEXT.md).

Every entry point is a Makefile target. `make help` lists them.

## Toolchain

| Tool | Version | Source of truth |
|---|---|---|
| Go | pinned per module; Go 1.21+ fetches it | `go.mod` in `daemon` and `desktop` |
| Node.js | 24+ | `engines` in `webapp/package.json` |
| pnpm | 11+ | `engines` and `packageManager` in `webapp/package.json` |
| jq | any; `make test` and the release scripts use it | `make check-tools` |
| WebKitGTK dev files | 4.1 (Linux, desktop shell only) | `make check-webview` |
| debhelper, rpm | packaging only | `debian/control`, `packaging/rpm/homeshell.spec` |
| rsvg-convert (librsvg) | `make icon` only | [App icon](#app-icon) |

- Two Go modules: `daemon` and `desktop`. Each has its own `go.mod`; CI fails when
  `go mod tidy` would change either.
- The web app is an Nx workspace under `webapp/` (pnpm workspaces): `apps/web`, `apps/web-e2e`,
  `packages/model`, `packages/components`. Vite builds and serves it, vitest unit-tests it,
  Playwright drives the e2e suites, ESLint and `tsc` check it.

## Setup

```sh
make setup   # Go modules, pnpm workspace, Playwright's Chromium
```

- `make check-tools` (run by `setup`) reports every missing tool at once.
- For the desktop shell on Linux, install the webview dev files:
  `sudo apt-get install libwebkit2gtk-4.1-dev` (Fedora: `webkit2gtk4.1-devel`).
- **Log out and back in after any apt operation on `libwebkit2gtk-*`**, removals included.
  Why: WebKitGTK apps started in a session that predates the change open a window that never
  maps, and running ones hang. A plain GTK window (`zenity --info --text=test`) still works.
- A package missing a file after an interrupted install survives `pnpm install`, which reports
  "Already up to date". Fix it with `rm -rf webapp/node_modules && make setup`.

## Build

| Target | Produces |
|---|---|
| `make build` | Web app, embedded into `bin/homeshell` |
| `make build-webapp` | `webapp/apps/web/dist` |
| `make embed` | Copies the web build into `daemon/internal/webui/dist` |
| `make build-daemon` | `bin/homeshell` (runs `embed`) |
| `make build-desktop` | `bin/homeshell-desktop` (CGO and a system webview) |
| `make archive` | `dist/homeshell-<os>-<arch>.tar.gz`, the standalone daemon |
| `make deb`, `make rpm` | The Linux package in `dist/` (`deb-quick` skips the Build-Depends check) |
| `make dmg` | `dist/HomeShell-<version>-<arch>.dmg` (macOS only) |
| `make app-macos` | `bin/HomeShell.app`, both binaries in a bundle (macOS only) |
| `make clean` | Removes `bin/`, `dist/`, the web build and the embedded copy |

- `VERSION` comes from `scripts/version.sh`: the release tag on a tagged commit, otherwise
  `git describe` against the latest release tag (`0.0.0-g<sha>` before the first one).
  `PACKAGE_VERSION` is its deb/rpm form, where snapshots sort between releases.
- `homeshell` also links `COMMIT` and `BUILD_CHANNEL`. Only `make archive` with
  `BUILD_CHANNEL=rolling` or `stable` produces a binary that updates itself
  ([Self-update](ARCHITECTURE.md#self-update)).
- The packaging targets embed the web build that exists; run `make build-webapp` first.
- The session bridge is `bin/homeshell` itself, run as `homeshell bridge serve`, so there is no
  separate bridge binary ([Session bridge](ARCHITECTURE.md#session-bridge)).
- `homeshell` is built with `CGO_ENABLED=0`; CGO is confined to the `desktop` module
  ([Desktop shell](ARCHITECTURE.md#desktop-shell)).

### Desktop shell

- `webview_go` asks pkg-config for `webkit2gtk-4.0`, which Ubuntu dropped in 24.04.
  `packaging/linux/pkgconfig/` answers that request from 4.1. Why that is sound: 4.1 is the same
  C API, built against libsoup3.
- `make build-desktop` uses the shim whenever 4.1 is installed, and a system 4.0 only when 4.1
  is missing. Why: a dev build then links what a release links.
- It then runs `check-desktop-linkage`, which fails unless the binary links
  `libwebkit2gtk-4.1`. Why: the Go build cache ignores `PKG_CONFIG_PATH`, so a cached object can
  silently link the other version. The fix it suggests is `go clean -cache`.
- macOS (WKWebView) needs no extra dev package.
- On macOS, run the shell from `bin/HomeShell.app`, not the bare binary. Why: Finder opens a
  binary outside a bundle in Terminal, and the menu bar, Dock and `Info.plist` settings come
  from the bundle.

## Run

| Target | Runs |
|---|---|
| `make run` | `make build`, then `bin/homeshell serve` at debug level on `127.0.0.1:8420` |
| `make run-local` | Same, with all data in `db/<branch>` (gitignored) |
| `make dev` | Daemon via `go run` and the Vite dev server (`http://localhost:4200`) side by side |
| `make dev-local` | Same, with data in `db/<branch>` |
| `make dev-demo` | Same, with `serve -demo` (fake provider, seeded workstreams) |
| `make dev-daemon`, `make dev-webapp` | One half of `make dev` |
| `make run-desktop` | Builds everything and opens the desktop window (`bin/HomeShell.app` on macOS) |
| `make run-desktop-local` | Same, attached to the `make run-local` daemon |
| `make dev-update` | The self-update flow against a fake release server |

- `DAEMON_ARGS` passes extra `serve` flags, e.g. `make run DAEMON_ARGS=-log-level=verbose`.
  Flags are in [CONFIGURATION.md](CONFIGURATION.md#command-line-flags).
- `make run-desktop` alone uses the platform data directory on `:8420`, so next to a
  `make run-local` daemon it collides rather than attaches. Use `make run-desktop-local`.
- The desktop targets pass `HOMESHELL_HOME_DIR` and `HOMESHELL_ADDR` to the shell. On macOS
  they go through `open --env`, and `make` returns when the app quits.
- `make dev-webapp` runs Vite directly, not `nx dev`. Why: Nx puts the shared terminal in raw
  mode, so Ctrl-C stops reaching the `make -j2` group, and it leaks the detached Vite process.

### Dev server and token

In dev, Vite serves the UI and proxies `/api` to the daemon (`webapp/apps/web/vite.config.mts`).
The daemon never sets its auth cookie there, so the proxy adds the token as a Bearer header.

| Variable | Read by | Effect |
|---|---|---|
| `HOMESHELL_DAEMON_URL` | Vite, Playwright | Daemon the proxy targets; Vite's default is `http://127.0.0.1:8420` |
| `HOMESHELL_WEB_URL` | Playwright | Dev server the UI suite opens; default per checkout ([End-to-end](#end-to-end)) |
| `HOMESHELL_API_TOKEN` | Vite, Playwright, daemon | Token the daemon pins and the proxy and e2e specs send |

- The `dev*` targets pin `HOMESHELL_API_TOKEN` to `homeshell-dev-token` unless it is set to a
  non-empty value. An empty or whitespace-only value counts as unset everywhere.
- Without a token Vite warns at startup and every proxied request gets a `401`.

### Calling the API by hand

Every `/api` request needs the token. Read it and the address from the discovery file
`daemon.json` in the daemon's data directory:

```sh
state="${XDG_DATA_HOME:-$HOME/.local/share}/homeshell/daemon.json"   # Linux default
addr=$(jq -r .address "$state")
curl -s -H "Authorization: Bearer $(jq -r .token "$state")" "http://$addr/api/projects"
```

- For `make run-local` the file is `db/<branch>/daemon.json`; for the shared e2e daemon,
  `db/e2e/daemon.json`. Other locations are in [CONFIGURATION.md](CONFIGURATION.md#data-directory).
- A generated token rotates on every start, including the restart `homeshell update` performs,
  so re-read it rather than exporting it once. CLI verbs such as `homeshell status` need none of
  this: they read the discovery file themselves.
- Endpoints and auth rules are in [API.md](API.md).

### Self-update

`make dev-update` builds `bin/homeshell` at `CURRENT_VERSION` (`0.0.1`), a "new" binary at
`UPDATE_VERSION` (`0.0.2`), then runs `scripts/fake-release-server.sh` on `UPDATE_PORT`
(`9876`), the daemon pointed at it with `HOMESHELL_UPDATE_BASE_URL`, and Vite. The fake server
serves the stable channel's layout ([Self-update](ARCHITECTURE.md#self-update)).

- Both binaries are stamped `BUILD_CHANNEL=stable`. Why: a build without a channel never updates
  itself, and the installed one should be able to update again.
- The current version is pinned. Why: on a tagged checkout `scripts/version.sh` is above
  `0.0.2`, and the updater would find nothing newer.
- The parallel stage runs with `PREBUILT=1` and builds nothing. Why: two concurrent `embed` runs
  `rm -rf` the embed directory while a `go build` reads it.

## Test

What to test and at which level is in [AGENTS.md](../AGENTS.md#testing-requirements).

`make test` runs, in order:

1. `test-docs-lint`: the docs lint's own tests (`scripts/docs-lint/lint.test.sh`).
2. `test-release-scripts`: `scripts/release.test.sh`.
3. `test-e2e-summary`: `scripts/e2e-summary.test.sh`, for the CI summary of e2e results.
4. `test-icon`: the favicon script's tests (`packaging/favicon.test.sh`).
5. `test-macos-app`: the macOS app bundle script's tests (`packaging/macos/build-app.test.sh`),
   which do nothing on another system.
6. `check-dev-targets`: see [Dev-target gate](#dev-target-gate).
7. `check-macos-target`: see [macOS target gate](#macos-target-gate).
8. `go test -tags=dev ./...` in `daemon`. The bridge integration test (`sbridge/bridgecli`) runs
   the real `bridge serve`, with the test binary itself as the bridge.
9. `go test ./internal/...` in `desktop`. On macOS the `appmenu` tests build a real menu bar and
   the `filepanel` test opens a WKWebView, so they need a logged-in GUI session; elsewhere these
   tests need no webview.
10. `pnpm nx run-many -t test` in `webapp`: vitest for every project.

Single tests:

```sh
cd daemon && go test -tags=dev ./internal/store -run TestName
cd webapp && pnpm nx test @homeshell/web -- src/app/offline-reason.spec.ts
cd webapp/apps/web-e2e && pnpm exec playwright test src/api/logs.spec.ts
```

- `-tags=dev` includes daemon tests that plain `go test` skips; always pass it.
- A daemon test that runs `serve` must isolate both the discovery file and the data directory
  (`t.Setenv("XDG_DATA_HOME", t.TempDir())`). Why: otherwise it loads the developer's real
  projects, and startup on a machine with many of them blows the test's deadline.
- vitest has no `jest-dom` matchers; assert on DOM properties (`.checked`, `.disabled`).
- ESLint bans bare `location` and `history`; write `window.location`.

### End-to-end

`make test-e2e` runs every Playwright project (`webapp/apps/web-e2e/playwright.config.ts`);
`E2E_ARGS` passes arguments to Playwright, such as `E2E_ARGS='--project=api'`:

- `api`: black-box HTTP against the daemon, no browser.
- `ui`: Chromium against Vite, which proxies to the daemon as in `make dev`. It emulates
  Desktop Chrome on Linux on every host.
- `ui-mac`: the keyboard specs of `ui`, which the project's `testMatch` names, in Desktop Chrome
  on macOS, where the app's keys differ.

A spec presses the app's Ctrl/Cmd as `` `${mod}+K` `` with the `mod` fixture of `src/fixtures.ts`,
and checks the `mac` fixture for what else differs. Both follow the project's user agent, as the
app's `isMac` does. Lint rejects `ControlOrMeta`, which follows the host instead.

A shortcut of the browser itself, such as paste, follows the host and not the user agent: a spec
picks its key from `process.platform`, as `session-attach-image.spec.ts` does.

Playwright starts both servers itself:

```mermaid
flowchart LR
  P[Playwright] -->|api suite| D["daemon (root/bin/homeshell, -demo)<br/>127.0.0.1:port, db/e2e"]
  P -->|ui and ui-mac suites| C[Chromium] --> V["Vite<br/>127.0.0.1:port+1"] -->|/api + token| D
  P -->|some specs| I["isolated daemons<br/>127.0.0.1:0, root/h/…"]
```

- Every run belongs to its checkout's **e2e root**, `$TMPDIR/hs-e2e-<hash>` from a hash of the
  checkout path (`src/e2e-env.ts`). The ports come from the same hash, a daemon port and Vite's
  next to it; `HOMESHELL_DAEMON_URL` and `HOMESHELL_WEB_URL` override them. Why: two checkouts or
  worktrees can run the suite at once without sharing a server, a lock or a binary.
- The root holds `bin/` (the run's one daemon build), `h/` (isolated daemon homes and fixture
  dirs), `run/` (the shared daemon's `XDG_RUNTIME_DIR`, where its bridge sockets go) and
  `settings.lock`.
- An isolated home (`isolatedHome` in `src/isolated-daemon.ts`) is its daemon's
  `XDG_RUNTIME_DIR` too. Why: the teardown stops every bridge with a socket under the home
  (`bridgeSockets`).
- The daemon web server builds `bin/homeshell` and runs it; every spec and helper runs that same
  binary. `src/global-setup.ts` rebuilds it only when a reused daemon skipped the build. Why: web
  servers start before `globalSetup`, and one build per run instead of one per worker.
- The daemon runs with `-demo` from a freshly wiped `db/e2e`, with a pre-seeded `settings.json`
  that turns notifications off. Its environment points the update server at nothing, turns the
  native folder dialog off and slows fake session starts
  ([test variables](CONFIGURATION.md#for-tests)).
- The token is `e2e-fixed-api-token` unless `HOMESHELL_API_TOKEN` is set.
- `playwright.config.ts` clears `HOMESHELL_SETTINGS_FILE`, so every daemon of the run reads the
  `settings.json` in its own home rather than one the shell names.
- Some specs start a daemon of their own on an ephemeral port: `src/isolated-daemon.ts` for
  restarts and for a daemon with no projects, `src/enclave-helpers.ts` for Enclave sessions. A
  `ui` spec reaches either kind through `browserServer` (`src/ui/browser-server.ts`), which
  serves vite and that daemon's `/api` at one origin. The `enclave-helpers.ts` daemon replaces the
  `enclave` CLI with a fixture script that keeps its state in the directory
  `HOMESHELL_ENCLAVE_FIXTURE` names, so no Docker is needed. Its seeded `settings.json` names a
  second fixture script as the custom terminal command; that one records its arguments in
  `terminal.json` in the fixture directory and opens no window. `isolatedDaemon({ inventoryMs })`
  sets the inventory check interval ([test variables](CONFIGURATION.md#for-tests)), and
  `cliContainer` writes a container as a terminal `enclave` would leave it, for the specs on
  sessions started with the CLI.
- `src/global-teardown.ts` stops the shared daemon's bridges, kills and reports any process
  still running from the root (bridges, isolated daemons, fixture scripts), and deletes `h/`.
  A leftover process fails the run.
- One run per checkout: `src/global-setup.ts` takes the root's `run.lock` (`src/run-lock.ts`)
  and fails a second run with the first one's pid; a lock left by a run that died is taken
  over. Why: the teardown acts on the whole root. To run two at once, use another worktree.
- Locally 4 workers; with `CI` set, Playwright's default. With `CI` set, Playwright also never
  reuses a running server, forbids `test.only`, retries failures twice and writes
  `test-output/results.json`, which the CI job turns into its list of failed and flaky tests.

| Variable | Effect |
|---|---|
| `HOMESHELL_E2E_ROOT` | The e2e root, instead of `$TMPDIR/hs-e2e-<hash>` |
| `HOMESHELL_E2E_BIN` | The daemon binary the run builds and uses, instead of `<root>/bin/homeshell` |
| `PW_WORKERS` | Worker count, a number or a percentage, instead of 4 (local runs only) |

Writing e2e specs:

- All specs share one daemon and run in parallel, so a spec never resets global state in hooks.
  Assert per-request contracts and leave persistence to Go unit tests.
- Hold `withSettingsLock` (`src/settings-lock.ts`) around anything that writes settings, changes
  the live log level, or reads what a setting decides (such as `workstreams.location`). Why: a
  settings write replaces the whole document, so two unlocked writers undo each other.
- A test establishes the state it relies on, under the lock, rather than expecting the daemon's
  defaults. A settings writer puts the document back in `finally`.
- Assertions on shared data (demo workstreams, the session list) allow every state another test
  can leave it in, `starting` included.
- An isolated daemon goes through the shared teardown: register it with `trackIsolatedHome` and
  add `test.afterEach(disposeIsolatedDaemons)` (`src/isolated-daemon.ts`). It stops the daemon's
  bridges, then the daemon, then deletes its home. Why: a test's `finally` doesn't run on a
  timeout, and a bridge outlives its daemon.
- Run the daemon as `homeshellBin` (`src/e2e-env.ts`); never `go run` or `go build` in a spec.
  A spec that needs a differently stamped build uses `buildDaemonVariant`. Scratch dirs come from
  `scratchDir`, so they sit under the root.
- A raw `fetch` uses the `baseURL` fixture. Why: `HOMESHELL_DAEMON_URL` is not set in the test
  process, so a local fallback constant points at the wrong port.
- A ui spec imports `test` and `expect` from `src/fixtures.ts`, not `@playwright/test`. Its
  `page.goto` and `page.reload` then load the page again (`src/page-load-retry.ts`):
  - at most 4 times, after a growing, jittered pause, when a host network change aborted the
    document or a script, or stalled the load past 10 s. Why: any Docker network or address
    change makes Chromium abort in-flight requests, `127.0.0.1` included, and the app never
    mounts.
  - once, with only the test timeout as its limit, when a load passed 10 s with no network
    change seen. Why: a cold Vite load on a slow runner can take that long; the second load
    finds the module cache warm.

  Pages a spec opens itself (`browser.newContext`) don't get the retry.

When e2e fails strangely:

- **Unrelated failures after a daemon change:** outside CI Playwright reuses a server already
  listening, which runs the old build. `pgrep -fa '[h]s-e2e-.*serve -demo'` shows it with its
  `-addr`; stop it.
- **Many UI timeouts with an empty page:** check `df -h /tmp`. Chromium profiles go there, and
  through Nx a full disk shows up only as timeouts. Run one spec with `playwright test` to see the
  real error.
- **A `network-changed-retry` annotation on a test:** a host network change aborted its page
  load and the fixture loaded the page again. A test that still fails with
  `net::ERR_NETWORK_CHANGED` hit it mid-test or on 5 loads in a row; that is not retried.
- **A `slow-load-retry` annotation on a test:** its first page load passed 10 s with no network
  change seen and the fixture loaded the page again. Often seen on a cold start; a test that
  shows it on every run points at a slow page.

### Dev-target gate

`check-dev-targets` (part of `make test`) dry-runs every `dev*` target and checks that:

- each parses and has a recipe;
- `HOMESHELL_API_TOKEN` reaches a dev recipe's environment non-empty (via `print-dev-token`);
- `make dev-update` wipes the embed directory exactly once.

Why: no other test runs these targets, and CI never does. A `.PHONY` target with no recipe exits
`0`, and the e2e suite pins its own token, so a broken `make dev` would otherwise stay green.

### macOS target gate

`check-macos-target` (part of `make test`, a no-op off macOS) checks that a target run as a goal
of its own gets `MACOSX_DEPLOYMENT_TARGET` and the matching `CGO_CFLAGS` (via
`print-macos-target`).

Why: a binary built without them targets the SDK's macOS, and `make app-macos` then refuses to
bundle it. Setting them on the packaging targets alone misses `make build-desktop app-macos`,
where the shell is built before `app-macos` asks for it.

## Lint

`make lint` runs:

1. `docs-lint` (`scripts/docs-lint/lint.sh`): Markdown lines over 120 characters, relative
   Markdown links to files that don't exist, and references to missing `docs/*.md` files in code
   comments. The script's header lists the exemptions.
2. `check-icon`: the favicon matches the app icon ([App icon](#app-icon)).
3. `gofmt -l` on `daemon/` and `desktop/`; `make fmt` fixes it.
4. `go vet -tags=dev ./...` in `daemon`, `go vet ./internal/...` in `desktop`.
5. `pnpm nx run-many -t lint typecheck` in `webapp`.

## Docs

The rules for which doc a change updates, and how to write it, are in
[AGENTS.md](../AGENTS.md#documentation). The index is [README.md](README.md).

- The PR template (`.github/pull_request_template.md`) asks for tests, docs and changelog.

### Demo GIF

`scripts/demo-video/run.sh` re-records `docs/assets/homeshell-demo.gif`, the README's demo, and
`homeshell-demo.mp4` next to it, the same cut at full size. Real Claude Code agents do the work.

```sh
make build
ANTHROPIC_API_KEY=... scripts/demo-video/run.sh
```

- **Needs:** Linux with Xvfb, metacity, gnome-terminal, dbus-run-session, xdotool, xwininfo,
  ffmpeg, python3 and the DejaVu fonts; podman with the `enclave` CLI; `claude` on `PATH`;
  Playwright's Chromium (`make setup`).
- **Costs:** the agents' model use is billed to `ANTHROPIC_API_KEY`. Why a key: a copy of your
  Claude login would share its rotating refresh token with your own installation.
- **Demo home:** `setup.sh` builds a throwaway `HOME` with Claude Code's first-run screens already
  answered, an Enclave config with only the built-in features plus `playwright-mcp`, and the
  projects in `projects/`, copied to `DEMO_PROJECTS`. Your own `~/.claude`, Enclave config and
  HomeShell data are only read. Why outside `$HOME`: the paths show in the video.
- **Take:** `xsession.sh` runs a virtual desktop; `take.sh` starts a daemon there, `seed.mjs`
  gives it projects, worktrees and finished sessions (`layout.json`), and `story.mjs` plays the
  story with the real X pointer (`desktop.mjs`) while ffmpeg records the screen.
- **Cut:** `story.mjs` marks where it waits on agents; `encode.sh` speeds those stretches up to a
  few seconds with a badge. The container's start and waits for a notification to clear are cut.
- **Re-takes:** agents differ from run to run, so look at the result. A take that times out
  prints the waiting session's last screen.
- **Cleanup:** deletes the demo home, which holds the key (also when `setup.sh` fails), then
  stops the demo's daemon, bridges, desktop and the containers of the demo projects, by exact
  match only.
- **Wipes:** `DEMO_ROOT` and `DEMO_PROJECTS` are deleted at the start of a run. A non-empty folder
  without the `.homeshell-demo` mark a previous run left is refused.
- Env: `DEMO_PROJECTS` (default `/tmp/code`), `DEMO_ROOT` (default `/tmp/homeshell-demo`),
  `DEMO_PORT`, `DEMO_DISPLAY` (must be free), `DEMO_KEEP=1` (keep the raw take and the daemon's
  data), `DEMO_SKIP_CONTINUE=1` (end before the old conversation is continued), `DEMO_WIDTH`,
  `DEMO_FPS`, `DEMO_FAST_SECONDS`, `FFMPEG`.

## CI

`.github/workflows/ci.yml` runs on every pull request and on pushes to `main`. A new push to a
pull request cancels its running checks.

| Job | Runs |
|---|---|
| Docs lint and release scripts | `docs-lint`; tests of it, `release.sh`, `e2e-summary.sh`, `favicon.sh`; `check-icon` |
| Daemon | `go mod tidy` check, `go vet`, `go test -tags=dev`, cross-compile |
| Desktop shell | `go mod tidy` check, vet and test `./internal/...`, `make build-desktop` |
| Desktop shell on macOS | The same vet, test, and build, `build-app.test.sh`, `check-macos-target` |
| Webapp | `nx run-many -t lint typecheck test`, production build |
| Binary build & e2e | `make build`, `make test-e2e` of `api` and `ui`; lists failed and flaky tests, uploads output |
| macOS | `make build`, `make test-e2e` of `api` and `ui-mac`; lists and uploads as above; `go test -tags=dev` |

- CI calls the steps directly rather than `make test` or `make lint`. A step added to one of
  those targets must be added to `ci.yml` too.
- The daemon job cross-compiles for macOS. Why: releases also build on macOS, and this catches a
  Linux-only syscall in seconds.
- The desktop jobs build the CGO binary. The macOS job also compiles and tests the Objective-C
  menu bar code, which Linux skips.
- The `macos` job runs on `macos-15`. Why: tests that passed on Linux have failed on macOS,
  where developers run them too. It leaves `ui` to Linux and runs `ui-mac`, the keyboard specs
  as on a Mac, which Linux leaves to it. Its daemon tests run last, even after a failed e2e
  step. Why: one runner reports both, and a failed Go test doesn't hide the e2e results.
- `release-assets-smoke.yml` builds every release artifact for a pull request that touches
  packaging (`Makefile`, `debian/`, `packaging/`, the asset workflow, `go.mod`). It publishes
  nothing.
- Workflows pin every action to a full commit SHA, with its release tag in a comment. Why: a tag
  can be moved to other code, and the release jobs hold a token that can write releases.

## Releases

Two channels, both published to [download.eclipse.org/enclave/homeshell][downloads] and to GitHub
releases:

- **rolling**: every push to `main` replaces `rolling/` and the `rolling` GitHub pre-release.
- **stable**: a `vX.Y.Z` tag, or `vX.Y.Z-alpha.N`, `-beta.N`, `-rc.N` for a pre-release, goes to
  `releases/<version>/` after a maintainer promotes it.

```mermaid
flowchart LR
  P[push to main] --> RA1[release assets]
  RA1 --> DL1[(rolling/ and rolling/latest)]
  DL1 --> GR1[(GitHub release: rolling)]
  T[push tag vX.Y.Z] --> RA2[release assets]
  RA2 --> D[(draft GitHub release)]
  D -->|maintainer runs Promote Release| DL2[(releases/X.Y.Z/ and releases/latest)]
  DL2 --> GR2[(published GitHub release)]
```

| Workflow | Does |
|---|---|
| `reusable-release-assets.yml` | Builds every artifact once into one `release-assets` artifact |
| `rolling.yml` | Publishes a `main` build to `rolling/`, then recreates the `rolling` release |
| `release.yml` | On a release tag: builds and attaches the assets to a draft release |
| `promote-release.yml` | Manual: publishes a reviewed draft to `releases/<version>/`, then on GitHub |

A release contains:

| File | Built by | Updates itself |
|---|---|---|
| `homeshell-{linux,darwin}-{amd64,arm64}.tar.gz` | `make archive`, channel-stamped | yes |
| `homeshell_<pkg-version>-1_amd64.deb` | `make deb-quick` on Ubuntu 24.04 | no |
| `homeshell-<pkg-version>-1.<dist>.x86_64.rpm` | `make rpm` on Fedora | no |
| `HomeShell-<version>-{arm64,amd64}.dmg` | `make dmg` on macOS | no |
| `checksums.txt` | SHA-256 of every file above | |

- The self-updater reads `rolling/latest` (a commit) or `releases/latest` (a version) and the
  files beside it ([Self-update](ARCHITECTURE.md#self-update)). Packages and the macOS app
  carry no channel and are updated by installing a newer one.
- Assets are built once. Promote Release checks the draft's files against the tag build's own
  artifact and the `homeshell-release` marker in the draft notes, then publishes those bytes.
  Why: a release must be exactly what was reviewed, with no rebuild in between.
- A release directory is immutable and `releases/latest` only moves forward. Pre-releases are
  published but never become latest.
- Package names have `~` replaced (`scripts/github-asset-name.sh`) before `checksums.txt` is
  written. Why: GitHub renames assets on upload, and both download locations must agree.
- There is no native Windows build and the Go code has no Windows code paths: Windows users run
  the Linux build in WSL. Why: the session bridge and Enclave are Unix-only.
- Linux packages are amd64 only, because CI builds `homeshell-desktop` for amd64 only. arm64
  users use the daemon archive and a browser.
- The `.deb` takes its WebKitGTK dependency from the binary (`dpkg-shlibdeps`); the `.rpm` names
  `webkit2gtk4.1` and gets the sonames from the binary too.
- Archives, Linux packages and macOS app bundles include `LICENSE`, `NOTICE.md`,
  `THIRD-PARTY-NOTICES.txt` and the Herdr license under `licenses/herdr/LICENSE`. Linux packages
  install these under `/usr/share/doc/homeshell`; macOS apps use `Contents/Resources`.
- macOS artifacts are unsigned, so Gatekeeper blocks the first open (`TODO(signing)` in
  `packaging/macos/build-app.sh`).
- `packaging/macos/build-app.sh` assembles `HomeShell.app` for both `make dmg` and
  `make app-macos`; `make dmg` then wraps it in a disk image with an `/Applications` link.
- The macOS app runs on macOS 13 or later (`MACOS_MIN` in the `Makefile`), and `build-app.sh`
  fails if a binary needs a later one. Why: without the deployment target cgo links for the
  runner's SDK, and the app refuses older systems. Every `make` recipe on macOS gets the target,
  so any goal builds binaries the bundle accepts (see [macOS target gate](#macos-target-gate)).
  The daemon gets the minimum of the Go that built it, whatever the target, so a Go that needs a
  later macOS means raising `MACOS_MIN`.
- Publishing uses the `SCP_USERNAME`, `SCP_KEY` and `SCP_PASSPHRASE` organization secrets for
  `projects-storage.eclipse.org` (Otterdog). Forks build but never publish.

[downloads]: https://download.eclipse.org/enclave/homeshell/

### Changelog notes

PRs do not edit `CHANGELOG.md`, except the release-prep PR. Why: the PR number is unknown until
the PR is open, and every open PR with an entry conflicts with every other on merge.

A PR describes its user-visible changes in the `changelog` block of its description, which the
PR template provides:

- One `- ` item per change, in the user's terms, wrapped lines indented by two spaces.
- A breaking change starts with `Breaking:` and says what to do instead.
- No PR or issue link: release prep adds it.
- `none` inside the block when users will not notice the change.
- The note can be corrected in the description until the release, without a commit.

```changelog
- Docs rebuilt from the code: a docs index, architecture, API, providers, configuration and
  developer guides, and a glossary.
```

Before tagging, a release-prep PR collects the notes of the PRs merged since the last tag, plus
any items still under `## Unreleased`, into `## X.Y.Z - YYYY-MM-DD` at the top of
`CHANGELOG.md`:

- Each item ends with a link to its PR.
- `Breaking:` items go under `### Breaking changes` in that section.
- Release prep may merge, reword or drop notes, e.g. when a later PR changes the same behavior or
  a PR was reverted.
- Last fixes go in the same PR, so the tagged source describes the release it belongs to.

The draft GitHub release's notes come from `scripts/release-notes.sh` (commit, downloads,
install instructions). Paste the release's `CHANGELOG.md` section into the draft before promoting
it, above the `homeshell-release` marker, which must stay.

### Testing a release locally

The release builds run on `main`, on tags, and on pull requests that touch packaging, so most
pull requests never exercise them.

- `make archive BUILD_CHANNEL=rolling` builds a self-updating archive for this machine;
  `GOOS`/`GOARCH` pick another platform.
- `make deb-quick` needs `debhelper` and `libwebkit2gtk-4.1-dev`; `make rpm` needs `rpm`, and
  builds more faithfully in a `fedora` container, where the release RPM is built.
- Both package builds read a source tarball of the checkout (tracked and untracked files, plus
  the embedded web UI), not the working tree, and pass `VERSION` and `COMMIT` in.
- `bash scripts/release.test.sh` (part of `make test`) checks version derivation, asset naming
  and the manifest check against throwaway repositories.

### App icon

`packaging/homeshell.svg` is the source of every icon. After changing it, run `make icon` and
commit what it writes:

- `packaging/linux/homeshell.png`, rendered at 512 px with `rsvg-convert` (Homebrew or distro
  `librsvg`). The `.deb`/`.rpm` install it, and `packaging/macos/build-icns.sh` scales it to
  every `.icns` size for `make dmg`. Why it is committed: the release builds need no SVG renderer.
- `webapp/apps/web/public/favicon.svg`, the web UI's favicon. `packaging/favicon.sh` derives it
  as text: the canvas cropped to the tile, without the tile's shadow.

`make check-icon`, in `make lint` and CI, fails when the favicon no longer matches the SVG.
`favicon.sh` fails when the edits it makes don't match exactly once, so an icon with a new layout
needs the script updated too. The PNG isn't checked. Why: renderer versions differ in output.

### Shipping a new binary

A binary in `make build` is not yet in any artifact. Add it to every path that assembles one:

- `debian/rules` and `packaging/rpm/homeshell.spec`, plus `scripts/verify-package.sh`.
- The `dmg` target in the `Makefile` and `packaging/macos/build-app.sh`.
- The `archive` target, if it belongs in the standalone daemon archive.

Self-update replaces only the running `homeshell`, so a second binary keeps its installed
version.
