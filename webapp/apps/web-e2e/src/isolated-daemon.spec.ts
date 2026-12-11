import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { afterAll, afterEach, describe, expect, it, vi } from 'vitest';

/** Where an e2e run keeps its files, and where teardown looks for bridges. */

const scratch = mkdtempSync(join(tmpdir(), 'hs-iso-'));

afterEach(() => {
  vi.unstubAllEnvs();
  vi.resetModules();
});

afterAll(() => rmSync(scratch, { recursive: true, force: true }));

async function load(env: Record<string, string>) {
  for (const [name, value] of Object.entries(env)) vi.stubEnv(name, value);
  vi.resetModules();
  return {
    env: await import('./e2e-env'),
    daemon: await import('./isolated-daemon'),
  };
}

describe('e2eRoot', () => {
  it('is HOMESHELL_E2E_ROOT when that is set', async () => {
    const root = join(scratch, 'named');
    const { env } = await load({ HOMESHELL_E2E_ROOT: root });
    expect(env.e2eRoot).toBe(root);
  });

  it('is a per-checkout dir in the temp dir otherwise', async () => {
    const { env } = await load({ TMPDIR: '/var/tmp', HOMESHELL_E2E_ROOT: '' });
    expect(env.e2eRoot).toMatch(/^\/var\/tmp\/hs-e2e-[0-9a-f]{6}$/);
  });
});

describe('isolatedHome', () => {
  it('makes a home that is its own runtime dir', async () => {
    const { daemon } = await load({ HOMESHELL_E2E_ROOT: join(scratch, 'ok') });
    const home = daemon.isolatedHome('abcd');
    expect(daemon.runtimeEnv(home)).toEqual({ XDG_RUNTIME_DIR: home });
  });

  it('takes a prefix and a root of any length', async () => {
    const root = join(scratch, 'x'.repeat(60));
    const { env, daemon } = await load({ HOMESHELL_E2E_ROOT: root });
    const home = daemon.isolatedHome('a-long-prefix');
    expect(home.startsWith(join(env.scratchRoot, 'a-long-prefix-'))).toBe(true);
  });
});

describe('bridgeSockets', () => {
  it('finds the sockets of every layout a daemon uses and nothing else', async () => {
    const { daemon } = await load({});
    const dir = join(scratch, 'layouts');
    const touch = (...parts: string[]) => {
      const file = join(dir, ...parts);
      mkdirSync(join(file, '..'), { recursive: true });
      writeFileSync(file, '');
      return file;
    };
    const expected = [
      touch('run', 'a.sock'),
      touch('enclave', 'run', 'b.sock'),
      touch('homeshell-abc', 'c.sock'),
      touch('.local', 'state', 'homeshell-abc', 'd.sock'),
    ];
    touch('other', 'e.sock');
    touch('run', 'a.exit.json');
    touch('homeshell-abc', 'deeper', 'f.sock');
    touch('.local', 'state', 'other', 'g.sock');

    expect(daemon.bridgeSockets(dir).sort()).toEqual(expected.sort());
  });

  it('finds nothing under a dir that does not exist', async () => {
    const { daemon } = await load({});
    expect(daemon.bridgeSockets(join(scratch, 'missing'))).toEqual([]);
  });
});
