import { expect, test } from '@playwright/test';
import {
  existsSync,
  mkdirSync,
  readFileSync,
  realpathSync,
  rmSync,
  symlinkSync,
} from 'node:fs';
import { join } from 'node:path';
import {
  afterChecks,
  attaches,
  betweenChecks,
  buildEnclaveFixture,
  calls,
  cliContainer,
  isolatedDaemon,
  projectAndWorkstream,
  removeEnclaveFixture,
  rowWhere,
} from '../enclave-helpers';
import { disposeIsolatedDaemons } from '../isolated-daemon';
import { git } from '../git-repo';
import { addEmptyProject } from '../projects';
import {
  addUntrackedWorktree,
  pollFor,
  sessionsOf,
  untrackedOf,
} from './workstream-helpers';

const background = 'enclave-codex-0123456789ab-bg';
const foreground = 'enclave-codex-0123456789ab';

test.describe('Enclave sessions started with the CLI', () => {
  test.skip(process.platform === 'win32', 'Host bridge requires Unix PTYs');
  test.beforeAll(buildEnclaveFixture);
  test.afterEach(disposeIsolatedDaemons);
  test.afterAll(removeEnclaveFixture);

  // A daemon with a project, and a container started "in a terminal" in it.
  async function setUp() {
    const daemon = await isolatedDaemon({ inventoryMs: 200 });
    const ws = await projectAndWorkstream(daemon);
    const dir = join(daemon.root, 'project');
    return { daemon, ws, dir };
  }

  test('adopts a background CLI session and attaches it once, across a daemon restart', async () => {
    test.setTimeout(60_000);
    const { daemon, ws, dir } = await setUp();
    try {
      cliContainer(daemon.fixture, {
        name: background,
        session: 'bg',
        dir,
        background: true,
      });
      const adopted = await rowWhere(ws, background, 'idle');
      expect(adopted.provider).toBe('enclave');
      expect(adopted.title).toBe('Codex');
      expect(adopted.details).toEqual([
        { label: 'Container', value: background },
      ]);
      expect(attaches(daemon.fixture)).toHaveLength(1);

      await daemon.restart();
      await rowWhere(ws, background, 'idle');
      // Several inventory checks after the restart it is still the one attach.
      await afterChecks(daemon.fixture);
      expect(attaches(daemon.fixture)).toHaveLength(1);
    } finally {
      await ws.remove();
      await daemon.stop();
    }
  });

  test('lists a foreground CLI session with its limits', async () => {
    test.setTimeout(60_000);
    const { daemon, ws, dir } = await setUp();
    try {
      cliContainer(daemon.fixture, {
        name: foreground,
        session: '',
        dir,
        background: false,
      });
      const listed = await rowWhere(ws, foreground, 'running');
      await afterChecks(daemon.fixture);
      expect(listed.capabilities).toEqual({
        live: false,
        takeOver: true,
        stopWarning:
          'It runs in a terminal; stopping it ends the session there too.',
        takeOverWarning:
          'This ends the session in its terminal and continues its conversation in HomeShell.',
        note: 'Running in a terminal. HomeShell cannot show its screen or send it text.',
      });
      expect(attaches(daemon.fixture)).toEqual([]);

      const prompt = await daemon.api.post(`${ws.base}/${foreground}/prompt`, {
        data: { text: 'hello' },
      });
      expect(prompt.status()).toBe(501);

      const opened = await daemon.api.post(`${ws.base}/${foreground}/open`, {
        data: { mode: 'terminal' },
      });
      expect(opened.status()).toBe(200);
      const recorded = join(daemon.fixture, 'terminal.json');
      await expect.poll(() => existsSync(recorded)).toBe(true);
      const terminal = JSON.parse(readFileSync(recorded, 'utf8')) as string[];
      expect(terminal.join(' ')).toContain('exec');
      expect(terminal.join(' ')).toContain(foreground);
    } finally {
      await ws.remove();
      await daemon.stop();
    }
  });

  test('a foreground session that ends becomes an ended row that continues in HomeShell', async () => {
    test.setTimeout(60_000);
    const { daemon, ws, dir } = await setUp();
    try {
      cliContainer(daemon.fixture, {
        name: foreground,
        session: '',
        dir,
        background: false,
        options: { allow_domains: ['y.org'] },
      });
      await rowWhere(ws, foreground, 'running');
      rmSync(join(daemon.fixture, `container-${foreground}.json`));
      const ended = await rowWhere(ws, foreground, 'done');
      expect(ended.capabilities).toBeUndefined();

      const started = await daemon.api.post(`${ws.base}/${foreground}/start`);
      expect(started.ok()).toBe(true);
      // Under its own name, which holds its conversation.
      const continued = await rowWhere(ws, foreground, 'idle');
      expect(continued.restartable).toBe(true);
      expect(continued.capabilities).toBeUndefined();
      expect(await ws.sessions()).toHaveLength(1);

      const last = calls(daemon.fixture, 'continue').at(-1) ?? [];
      expect(last).toContain('--background');
      expect(last).not.toContain('--name');

      const config = await daemon.api.get(
        `${ws.base}/${continued.id}/launch-config`,
      );
      expect((await config.json()).config).toEqual({
        enclave: { allowDomains: ['y.org'] },
      });
    } finally {
      await ws.remove();
      await daemon.stop();
    }
  });

  test('Restart in HomeShell continues an unnamed terminal session under its name', async () => {
    test.setTimeout(60_000);
    const { daemon, ws, dir } = await setUp();
    try {
      cliContainer(daemon.fixture, {
        name: foreground,
        session: '',
        dir,
        background: false,
      });
      await rowWhere(ws, foreground, 'running');

      const restarted = await daemon.api.post(
        `${ws.base}/${foreground}/restart`,
      );
      expect(restarted.status()).toBe(202);
      // The fixture, as Enclave, keeps the conversation per session name: under
      // another name the continue would find none and fail.
      const continued = await rowWhere(ws, foreground, 'idle');
      expect(continued.capabilities).toBeUndefined();
      expect(await ws.sessions()).toHaveLength(1);
      const last = calls(daemon.fixture, 'continue').at(-1) ?? [];
      expect(last).not.toContain('--name');
    } finally {
      await ws.remove();
      await daemon.stop();
    }
  });

  test('Continue leaves a session started again under its name to the terminal', async () => {
    test.setTimeout(60_000);
    const { daemon, ws, dir } = await setUp();
    try {
      const startInTerminal = () =>
        cliContainer(daemon.fixture, {
          name: foreground,
          session: '',
          dir,
          background: false,
        });
      startInTerminal();
      await rowWhere(ws, foreground, 'running');
      rmSync(join(daemon.fixture, `container-${foreground}.json`));
      await rowWhere(ws, foreground, 'done');

      // A plain `enclave` in the terminal takes the default container again,
      // and Continue is clicked before the next check found it.
      const stopsBefore = calls(daemon.fixture, 'stop').length;
      const started = await betweenChecks(daemon.fixture, () => {
        startInTerminal();
        return daemon.api.post(`${ws.base}/${foreground}/start`);
      });
      expect(started.status()).toBe(409);
      expect((await started.json()).error).toBe(
        'This session is running again, started outside HomeShell. It shows here as running in a moment.',
      );
      expect(calls(daemon.fixture, 'stop')).toHaveLength(stopsBefore);
      expect(calls(daemon.fixture, 'continue')).toHaveLength(0);
      const adopted = await rowWhere(ws, foreground, 'running');
      expect(adopted.capabilities?.takeOver).toBe(true);
    } finally {
      await ws.remove();
      await daemon.stop();
    }
  });

  test("skips another daemon's containers and profiles Enclave does not list", async () => {
    test.setTimeout(60_000);
    const { daemon, ws, dir } = await setUp();
    try {
      cliContainer(daemon.fixture, {
        name: 'enclave-codex-0123456789ab-hs-other',
        session: 'hs-other',
        dir,
        background: true,
      });
      cliContainer(daemon.fixture, {
        name: 'enclave-devbox-0123456789ab',
        session: '',
        dir,
        background: true,
        tool: 'devbox',
      });
      // A third one, adopted, shows the checks have run.
      cliContainer(daemon.fixture, {
        name: background,
        session: 'bg',
        dir,
        background: true,
      });
      await rowWhere(ws, background, 'idle');
      await afterChecks(daemon.fixture);
      expect((await ws.sessions()).map((s) => s.id)).toEqual([background]);
      expect(attaches(daemon.fixture)).toHaveLength(1);
    } finally {
      await ws.remove();
      await daemon.stop();
    }
  });

  test('adopts Theia IDE sessions, which open in the IDE', async () => {
    test.setTimeout(60_000);
    const { daemon, ws, dir } = await setUp();
    const ideForeground = 'enclave-theia-next-0123456789ab';
    const ideBackground = 'enclave-theia-next-0123456789ab-ide';
    try {
      // `enclave --tool theia-next` in a terminal, and one in the background.
      cliContainer(daemon.fixture, {
        name: ideForeground,
        session: '',
        dir,
        background: false,
        tool: 'theia-next',
      });
      cliContainer(daemon.fixture, {
        name: ideBackground,
        session: 'ide',
        dir,
        background: true,
        tool: 'theia-next',
      });
      const listed = await rowWhere(ws, ideForeground, 'running');
      expect(listed.capabilities).toEqual({
        live: false,
        takeOver: true,
        stopWarning:
          'It runs in a terminal; stopping it ends the session there too.',
        takeOverWarning:
          'This ends the session in its terminal and starts it again in HomeShell.',
        note: 'Running in a terminal. HomeShell cannot show its screen or send it text.',
        opensIn: 'ide',
      });
      const attached = await pollFor(`${ideBackground} listed`, () =>
        ws.session(ideBackground),
      );
      expect(attached.capabilities).toEqual({
        live: false,
        takeOver: false,
        opensIn: 'ide',
      });
      // Its container runs no agent, so there is nothing to send text to.
      const prompt = await daemon.api.post(
        `${ws.base}/${ideBackground}/prompt`,
        {
          data: { text: 'hello' },
        },
      );
      expect(prompt.status()).toBe(501);

      for (const name of [ideForeground, ideBackground]) {
        const opened = await daemon.api.post(`${ws.base}/${name}/open`, {
          data: { mode: 'terminal' },
        });
        expect(opened.status()).toBe(200);
        expect((await opened.json()).mode).toBe('ide');
      }
      // Open doesn't wait for the IDE, so its call may be logged a moment later, and the two
      // IDE commands run side by side.
      await expect
        .poll(() =>
          calls(daemon.fixture, 'theia-next')
            .map((call) => call.join(' '))
            .sort(),
        )
        .toEqual(
          [`theia-next ${ideForeground}`, `theia-next ${ideBackground}`].sort(),
        );
      // The IDE opened, not a terminal.
      expect(existsSync(join(daemon.fixture, 'terminal.json'))).toBe(false);
    } finally {
      await ws.remove();
      await daemon.stop();
    }
  });

  // Enclave reports a container's folders by their real paths, whatever path the project was added by.
  for (const via of ['by its path', 'through a symlink']) {
    test(`a CLI session in an untracked worktree is counted on its suggestion and shows once it is added, the project added ${via}`, async () => {
      test.setTimeout(60_000);
      const daemon = await isolatedDaemon({ inventoryMs: 200 });
      try {
        const repo = join(daemon.root, 'repo');
        mkdirSync(repo);
        await git(repo, 'init', '-q', '-b', 'main');
        await git(repo, 'commit', '-q', '--allow-empty', '-m', 'initial');
        const worktree = join(daemon.root, 'wt');
        await git(repo, 'worktree', 'add', '-q', '-b', 'wt', worktree);
        let projectPath = repo;
        if (via === 'through a symlink') {
          projectPath = join(daemon.root, 'repo-link');
          symlinkSync(repo, projectPath);
        }
        const projectId = await addEmptyProject(daemon.api, projectPath);
        const path = realpathSync(worktree);
        cliContainer(daemon.fixture, {
          name: background,
          session: 'bg',
          dir: path,
          projectDir: realpathSync(repo),
          background: true,
        });

        await pollFor('the session to be counted', async () =>
          (await untrackedOf(daemon.api, projectId)).find(
            (w) => w.path === path && w.sessionCount === 1,
          ),
        );
        const added = await addUntrackedWorktree(daemon.api, projectId, path);
        expect(added.status(), await added.text()).toBe(201);
        const workstreamId = (await added.json()).id;
        const shown = await pollFor('the session to show', async () =>
          (await sessionsOf(daemon.api, projectId, workstreamId)).find(
            (s) => s.id === background,
          ),
        );
        expect(shown.provider).toBe('enclave');
        expect(attaches(daemon.fixture)).toHaveLength(1);

        const base = `/api/projects/${projectId}/workstreams/${workstreamId}/sessions`;
        await daemon.api.delete(`${base}/${background}`);
        await daemon.api.delete(`/api/projects/${projectId}`);
      } finally {
        await daemon.stop();
      }
    });
  }
});
