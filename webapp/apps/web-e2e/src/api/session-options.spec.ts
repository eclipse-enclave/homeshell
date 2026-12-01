import { expect, test } from '@playwright/test';
import { writeFileSync } from 'node:fs';
import { join } from 'node:path';
import {
  buildEnclaveFixture,
  isolatedDaemon,
  projectAndWorkstream,
  removeEnclaveFixture,
} from '../enclave-helpers';
import { disposeIsolatedDaemons } from '../isolated-daemon';

interface Group {
  providerId: string;
  label: string;
  defaultOptionId?: string;
  options: {
    id: string;
    label: string;
    extension?: boolean;
    origin?: string;
    schema?: unknown;
  }[];
}

/** The fake provider's session options, as demo mode offers them. */
test.describe('session options', () => {
  test('name the session options on offer without their forms', async ({ request }) => {
    const res = await request.get('/api/session-options');
    expect(res.status()).toBe(200);
    const groups = (await res.json()) as Group[];
    const fake = groups.find((g) => g.providerId === 'fake');
    expect(fake?.options.slice(0, 2)).toEqual([
      { id: 'claude', label: 'Claude Code' },
      { id: 'codex', label: 'Codex' },
    ]);
    expect(fake?.defaultOptionId).toBeUndefined();
  });
});

/**
 * Enclave's own default tool (the `tool` key of its config) reaches the
 * clients, from the session options and a workstream's session schemas.
 */
test.describe('Enclave default tool', () => {
  test.skip(process.platform === 'win32', 'Host bridge requires Unix PTYs');
  test.beforeAll(buildEnclaveFixture);
  test.afterEach(disposeIsolatedDaemons);
  test.afterAll(removeEnclaveFixture);

  const enclaveIn = (groups: Group[]) =>
    groups.find((g) => g.providerId === 'enclave');

  test('is reported when Enclave selects an offered tool', async () => {
    const daemon = await isolatedDaemon();
    try {
      writeFileSync(join(daemon.fixture, 'default-tool'), 'theia-next');
      const options = enclaveIn(
        await (await daemon.api.get('/api/session-options')).json(),
      );
      expect(options?.options).toContainEqual({
        id: 'theia-next',
        label: 'Theia IDE (Next)',
      });
      expect(options?.defaultOptionId).toBe('theia-next');

      const ws = await projectAndWorkstream(daemon);
      const schemas = enclaveIn(
        await (
          await daemon.api.get(
            `/api/projects/${ws.id}/workstreams/${ws.ws.id}/session-schemas`,
          )
        ).json(),
      );
      expect(schemas?.defaultOptionId).toBe('theia-next');
    } finally {
      await daemon.stop();
    }
  });

  test('is left out when Enclave selects none, or one it does not offer', async () => {
    const daemon = await isolatedDaemon();
    try {
      const none = enclaveIn(
        await (await daemon.api.get('/api/session-options')).json(),
      );
      expect(none?.options.length).toBeGreaterThan(0);
      expect(none?.defaultOptionId).toBeUndefined();

      writeFileSync(join(daemon.fixture, 'default-tool'), 'gemini');
      const ws = await projectAndWorkstream(daemon);
      const schemas = enclaveIn(
        await (
          await daemon.api.get(
            `/api/projects/${ws.id}/workstreams/${ws.ws.id}/session-schemas`,
          )
        ).json(),
      );
      expect(schemas?.defaultOptionId).toBeUndefined();
    } finally {
      await daemon.stop();
    }
  });
});

/**
 * Before settings schema 3 the default agent was stored as "claude" and never
 * applied; that stored default becomes empty (""), which follows the provider's
 * own default, while a real choice stays.
 */
test.describe('default agent setting', () => {
  test.skip(process.platform === 'win32', 'Host bridge requires Unix PTYs');
  test.beforeAll(buildEnclaveFixture);
  test.afterEach(disposeIsolatedDaemons);
  test.afterAll(removeEnclaveFixture);

  test('a stored "claude" from before becomes empty', async () => {
    const daemon = await isolatedDaemon();
    try {
      for (const [stored, expected] of [
        ['claude', ''],
        ['codex', 'codex'],
      ]) {
        writeFileSync(
          join(daemon.root, 'settings.json'),
          JSON.stringify({
            schemaVersion: 2,
            settings: {
              notifications: { style: 'none' },
              sessions: { defaultAgent: { value: stored, useLastUsed: false } },
            },
          }),
        );
        await daemon.restart();
        const settings = await (await daemon.api.get('/api/settings')).json();
        expect(settings.sessions.defaultAgent.value).toBe(expected);
      }
    } finally {
      await daemon.stop();
    }
  });
});

/** A tool installed from an Enclave extension says so, and where from, wherever it is offered. */
test.describe('Enclave extension tools', () => {
  test.beforeAll(buildEnclaveFixture);
  test.afterEach(disposeIsolatedDaemons);
  test.afterAll(removeEnclaveFixture);

  test('are marked as installed, with the source they were added from', async () => {
    const daemon = await isolatedDaemon();
    try {
      writeFileSync(join(daemon.fixture, 'extension-tool'), '');
      const enclave = (groups: Group[]) =>
        groups.find((g) => g.providerId === 'enclave');
      const options = enclave(
        await (await daemon.api.get('/api/session-options')).json(),
      );
      expect(options?.options).toEqual([
        { id: 'codex', label: 'Codex' },
        { id: 'theia-next', label: 'Theia IDE (Next)' },
        {
          id: 'antigravity',
          label: 'Antigravity',
          extension: true,
          origin: 'eclipse-enclave/enclave-extensions',
        },
      ]);

      const ws = await projectAndWorkstream(daemon);
      const schemas = enclave(
        await (
          await daemon.api.get(
            `/api/projects/${ws.id}/workstreams/${ws.ws.id}/session-schemas`,
          )
        ).json(),
      );
      expect(
        schemas?.options.map(({ id, extension, origin }) => ({ id, extension, origin })),
      ).toEqual([
        { id: 'codex', extension: undefined, origin: undefined },
        { id: 'theia-next', extension: undefined, origin: undefined },
        {
          id: 'antigravity',
          extension: true,
          origin: 'eclipse-enclave/enclave-extensions',
        },
      ]);
    } finally {
      await daemon.stop();
    }
  });
});
