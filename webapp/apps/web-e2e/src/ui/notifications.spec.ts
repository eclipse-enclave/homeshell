import { expect, test } from '../fixtures';
import { setNotificationStyle } from '../notify-settings';

/**
 * The web app shows an in-app toast (the "UI notification" of issue #66) when
 * the daemon pushes a notification over SSE. e2e keeps notifications disabled
 * by default so the demo cycler never fires real OS-native ones; each test opts
 * the (process-global) daemon into the in-app style — SSE only, never the OS.
 * It deliberately never writes `none`/`native`/`both`, so the channel a
 * concurrent test may be reading is never silenced and no OS notification ever
 * fires. The demo simulator walks a session through waiting-for-input and
 * finishing every cycle, so a toast appears without any further action. The
 * toast is global (rendered at the app root), so it shows regardless of which
 * project is selected.
 *
 * Real OS-native notifications are shown by the daemon and are deliberately not
 * exercised here; this covers the in-app path, with the api suite covering the
 * daemon's SSE contract and unit tests covering toast rendering.
 */
test('shows a toast when a session waits for input', async ({ page, request }) => {
  test.setTimeout(60_000);
  await setNotificationStyle(request, 'in-app');
  await page.goto('/');

  const toast = page
    .getByRole('region', { name: 'Notifications' })
    .getByRole('alert')
    .filter({ hasText: /waiting for input/i })
    .first();

  await expect(toast).toBeVisible({ timeout: 40_000 });
});

test('clicking a waiting toast goes to its session, expanded, even from settings', async ({
  page,
  request,
}) => {
  test.setTimeout(60_000);
  await setNotificationStyle(request, 'in-app');
  await page.goto('/#/settings');

  const region = page.getByRole('region', { name: 'Notifications' });
  const open = region
    .getByRole('button', { name: /is waiting for input/ })
    .first();
  await expect(open).toBeVisible({ timeout: 40_000 });

  // The daemon titles a waiting toast "<session title> is waiting for input"
  // and its body "<project> · <workstream>".
  const [title, body] = (await open.innerText()).split('\n');
  const sessionTitle = title.replace(/ is waiting for input$/, '');
  const projectName = body.split(' · ')[0];
  await open.click();

  await expect(
    page
      .getByRole('navigation', { name: 'Projects' })
      .locator('[aria-current="true"]'),
  ).toContainText(projectName);
  // The session row, not the workstream card holding it, expanded with focus
  // in its send box, ready for the answer.
  const row = page.locator('li[data-nav-id]:focus-within');
  await expect(row).toContainText(sessionTitle);
  await expect(
    row.getByRole('button', { name: 'Toggle session details' }),
  ).toHaveAttribute('aria-expanded', 'true');
  await expect(
    row.getByRole('textbox', { name: 'Send text to session' }),
  ).toBeFocused();
  await expect(region.getByRole('alert').filter({ hasText: title })).toHaveCount(0);
});

// The desktop app tells the page of a click on a native notification with a
// window event (docs/ARCHITECTURE.md, "macOS notifications"). The native
// notification itself is the operating system's, so the test sends the event.
test('a notification clicked in the desktop app goes to its session, even from settings', async ({
  page,
  request,
}) => {
  interface Listed {
    id: string;
    name: string;
    workstreams: { id: string; sessions: { id: string; title: string }[] }[];
  }
  const { projects } = (await (await request.get('/api/projects')).json()) as {
    projects: Listed[];
  };
  // The demo's projects lead the list and stay for the whole run.
  const project = projects.find((p) =>
    p.workstreams.some((w) => w.sessions.length > 0),
  )!;
  const workstream = project.workstreams.find((w) => w.sessions.length > 0)!;
  const session = workstream.sessions[0];

  // The page can only go to a session once it has the daemon's state, which
  // the listed project shows. Settings is then reached without a reload.
  await page.goto('/');
  await expect(
    page.getByRole('navigation', { name: 'Projects' }),
  ).toContainText(project.name);
  await page.goto('/#/settings');
  await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();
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

  await expect(
    page
      .getByRole('navigation', { name: 'Projects' })
      .locator('[aria-current="true"]'),
  ).toContainText(project.name);
  await expect(page.locator('li[data-nav-id]:focus-within')).toContainText(
    session.title,
  );
});

// The demo moves a session on every few seconds, so newer toasts arrive while
// these wait, past the 6 s a toast lives on its own.
test('a toast stays while it has focus', async ({ page, request }) => {
  test.setTimeout(60_000);
  await setNotificationStyle(request, 'in-app');
  await page.goto('/');

  const region = page.getByRole('region', { name: 'Notifications' });
  const firstToast = region.getByRole('alert').first();
  await expect(firstToast).toBeVisible({ timeout: 40_000 });
  const title = (await firstToast
    .getByText(/waiting for input|finished/i)
    .textContent())!;
  const thisToast = region.getByRole('alert').filter({ hasText: title });

  await thisToast.getByRole('button', { name: 'Dismiss notification' }).focus();
  // Past the 6 s a toast lives on its own.
  await page.waitForTimeout(7_000);
  await expect(thisToast).toBeVisible();
});

test('a pointed-at toast stays put while newer ones arrive', async ({
  page,
  request,
}) => {
  test.setTimeout(60_000);
  await setNotificationStyle(request, 'in-app');
  await page.goto('/');

  const region = page.getByRole('region', { name: 'Notifications' });
  const firstToast = region.getByRole('alert').first();
  await expect(firstToast).toBeVisible({ timeout: 40_000 });
  const title = (await firstToast
    .getByText(/waiting for input|finished/i)
    .textContent())!;
  const thisToast = region.getByRole('alert').filter({ hasText: title });

  await thisToast.hover();
  // Past the toast's slide-in.
  await page.waitForTimeout(500);
  const before = await thisToast.boundingBox();
  await page.waitForTimeout(7_000);

  await expect(thisToast).toBeVisible();
  expect(await thisToast.boundingBox()).toEqual(before);
});

test('a notification toast can be dismissed', async ({ page, request }) => {
  test.setTimeout(60_000);
  await setNotificationStyle(request, 'in-app');
  await page.goto('/');

  const region = page.getByRole('region', { name: 'Notifications' });
  const firstToast = region.getByRole('alert').first();
  await expect(firstToast).toBeVisible({ timeout: 40_000 });

  // Target this specific toast by its title (unique per demo cycle) so a later
  // cycle's toast can't be mistaken for it after dismissal.
  const title = (await firstToast.getByText(/waiting for input|finished/i).textContent())!;
  const thisToast = region.getByRole('alert').filter({ hasText: title });

  await thisToast.getByRole('button', { name: 'Dismiss notification' }).click();
  await expect(thisToast).toHaveCount(0);
});
