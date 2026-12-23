import { expect, test, type APIRequestContext } from '@playwright/test';
import { withSettingsLock } from '../settings-lock';

/**
 * The terminal-emulator preference: the daemon lists the emulators its platform
 * supports and validates the choice stored in the settings document. Nothing
 * here opens a terminal window.
 */

async function putTerminal(
  request: APIRequestContext,
  terminal: { emulator: string; command: string; profile?: string },
) {
  const current = await (await request.get('/api/settings')).json();
  return request.put('/api/settings', { data: { ...current, terminal } });
}

test('GET /api/terminal-emulators lists the platform emulators', async ({
  request,
}) => {
  const res = await request.get('/api/terminal-emulators');
  expect(res.status()).toBe(200);
  const {
    automatic,
    emulators,
  }: {
    automatic: unknown;
    emulators: {
      id: string;
      label: string;
      installed: unknown;
      profiles?: unknown;
    }[];
  } = await res.json();
  expect(emulators.length).toBeGreaterThan(0);
  for (const emulator of emulators) {
    expect(emulator.label).not.toBe('');
    // A client wraps a label in "(not installed)" and "Automatic (…)".
    expect(emulator.label).not.toMatch(/[()]/);
    expect(typeof emulator.installed).toBe('boolean');
    // Only an emulator whose windows take a profile lists any.
    if (emulator.profiles !== undefined) {
      expect(Array.isArray(emulator.profiles)).toBe(true);
      for (const profile of emulator.profiles as unknown[]) {
        expect(typeof profile).toBe('string');
        expect(profile).not.toBe('');
      }
    }
  }
  // What Automatic opens windows in, by label: a listed emulator, which is then
  // an installed one, or whatever else $TERMINAL names; "" for nothing.
  expect(typeof automatic).toBe('string');
  const listed = emulators.find((emulator) => emulator.label === automatic);
  if (listed) expect(listed.installed).toBe(true);
});

test('PUT /api/settings round-trips a chosen emulator, a custom template and a profile', async ({
  request,
}) => {
  const {
    emulators: [first],
  } = await (await request.get('/api/terminal-emulators')).json();
  await withSettingsLock(async () => {
    try {
      for (const terminal of [
        { emulator: first.id, command: '', profile: '' },
        { emulator: 'custom', command: 'foot -e {command}', profile: '' },
        { emulator: 'auto', command: '', profile: 'HomeShell' },
      ]) {
        const put = await putTerminal(request, terminal);
        expect(put.status()).toBe(200);
        expect((await put.json()).terminal).toEqual(terminal);
        const stored = await (await request.get('/api/settings')).json();
        expect(stored.terminal).toEqual(terminal);
      }
    } finally {
      await putTerminal(request, { emulator: 'auto', command: '' });
    }
  });
});

test('PUT /api/settings stores a profile trimmed, and none when it is left out', async ({
  request,
}) => {
  await withSettingsLock(async () => {
    try {
      const put = await putTerminal(request, {
        emulator: 'auto',
        command: '',
        profile: '  My profile ',
      });
      expect(put.status()).toBe(200);
      expect((await put.json()).terminal.profile).toBe('My profile');

      const without = await putTerminal(request, {
        emulator: 'auto',
        command: '',
      });
      expect(without.status()).toBe(200);
      expect((await without.json()).terminal.profile).toBe('');
    } finally {
      await putTerminal(request, { emulator: 'auto', command: '' });
    }
  });
});

test('PUT /api/settings rejects a custom template without {command}', async ({
  request,
}) => {
  const res = await putTerminal(request, {
    emulator: 'custom',
    command: 'foot -e',
  });
  expect(res.status()).toBe(400);
  expect((await res.json()).error).toMatch(/^terminal\.command /);
});

test('PUT /api/settings rejects an emulator the platform does not support', async ({
  request,
}) => {
  const res = await putTerminal(request, {
    emulator: 'no-such-terminal',
    command: '',
  });
  expect(res.status()).toBe(400);
  expect((await res.json()).error).toMatch(/^terminal\.emulator /);
});
