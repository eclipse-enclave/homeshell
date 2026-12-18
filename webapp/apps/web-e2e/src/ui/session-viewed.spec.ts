import { expect, test } from '../fixtures';

/**
 * Looking at a session tells the daemon (POST …/sessions/{sid}/viewed), so
 * that it can withdraw the session's native notifications: expanding its row,
 * and clicking a notification about it. The demo's sessions are enough.
 */

interface Listed {
  id: string;
  name: string;
  workstreams: { id: string; sessions: { id: string; title: string }[] }[];
}

async function demoSession(
  request: import('@playwright/test').APIRequestContext,
) {
  const { projects } = (await (await request.get('/api/projects')).json()) as {
    projects: Listed[];
  };
  const project = projects.find((p) =>
    p.workstreams.some((w) => w.sessions.length > 0),
  )!;
  const workstream = project.workstreams.find((w) => w.sessions.length > 0)!;
  return { project, workstream, session: workstream.sessions[0] };
}

const viewedRequest =
  (sessionId: string) => (request: { url(): string; method(): string }) =>
    request.method() === 'POST' &&
    request.url().endsWith(`/sessions/${encodeURIComponent(sessionId)}/viewed`);

test('expanding a session row says the session was viewed', async ({
  page,
  request,
}) => {
  const { project, session } = await demoSession(request);
  await page.goto('/');
  await page
    .getByRole('navigation', { name: 'Projects' })
    .getByText(project.name, { exact: true })
    .click();
  const row = page
    .locator('li[data-nav-id]')
    .filter({ hasText: session.title })
    .first();
  const toggle = row.getByRole('button', { name: 'Toggle session details' });
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');

  const viewed = page.waitForRequest(viewedRequest(session.id));
  await toggle.click();
  await viewed;
});

// A click on a "finished" notification only focuses the row, so it reports the
// view itself. The desktop app's window event stands in for the click, as in
// notifications.spec.ts; an in-app toast's click takes the same path.
test('clicking a finished notification says the session was viewed', async ({
  page,
  request,
}) => {
  const { project, workstream, session } = await demoSession(request);
  await page.goto('/');
  await expect(
    page.getByRole('navigation', { name: 'Projects' }),
  ).toContainText(project.name);

  const viewed = page.waitForRequest(viewedRequest(session.id));
  await page.evaluate(
    (detail) =>
      (
        globalThis as unknown as { dispatchEvent(event: Event): boolean }
      ).dispatchEvent(
        new CustomEvent('homeshell:notification-opened', { detail }),
      ),
    {
      projectId: project.id,
      workstreamId: workstream.id,
      sessionId: session.id,
      kind: 'finished',
    },
  );
  await viewed;
});
