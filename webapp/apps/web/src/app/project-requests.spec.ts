import { afterEach, describe, expect, it, vi } from 'vitest';
import { markSessionViewed } from './project-requests';

function stubFetch(response: Partial<Response> | Error) {
  const fetchMock = vi.fn((_url: string, _init?: RequestInit) =>
    response instanceof Error
      ? Promise.reject(response)
      : Promise.resolve(response as Response),
  );
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('markSessionViewed', () => {
  it('posts to the session’s viewed route', async () => {
    const fetchMock = stubFetch({ ok: true, status: 204 });
    await markSessionViewed('p', 'w', 's');
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/projects/p/workstreams/w/sessions/s/viewed',
      { method: 'POST' },
    );
  });

  it('resolves and only logs when the daemon refuses', async () => {
    stubFetch({ ok: false, status: 404 });
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    await expect(
      markSessionViewed('p', 'w', 'starting-1'),
    ).resolves.toBeUndefined();
    expect(warn).toHaveBeenCalled();
  });

  it('resolves and only logs when the daemon is unreachable', async () => {
    stubFetch(new Error('offline'));
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => undefined);
    await expect(markSessionViewed('p', 'w', 's')).resolves.toBeUndefined();
    expect(warn).toHaveBeenCalled();
  });
});
