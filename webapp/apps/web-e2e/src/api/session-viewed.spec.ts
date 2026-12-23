import { expect, test } from '@playwright/test';
import {
  createProject,
  createSession,
  createWorkstream,
} from './workstream-helpers';

/**
 * POST /api/projects/{id}/workstreams/{wsId}/sessions/{sid}/viewed — a client
 * saying the user looked at a session, so that the daemon can withdraw the
 * session's native notifications. It answers for real sessions only.
 */
test.describe('POST …/sessions/{sid}/viewed', () => {
  test('is 204 for a session and 404 for an unknown one', async ({
    request,
  }) => {
    const projectId = await createProject(request, 'hs-viewed-e2e-');
    const wsId = await createWorkstream(request, projectId, 'viewed');
    const session = await createSession(request, projectId, wsId);
    const base = `/api/projects/${projectId}/workstreams/${wsId}/sessions`;

    const viewed = await request.post(`${base}/${session.id}/viewed`);
    expect(viewed.status()).toBe(204);

    const unknown = await request.post(`${base}/no-such-session/viewed`);
    expect(unknown.status()).toBe(404);
  });
});
