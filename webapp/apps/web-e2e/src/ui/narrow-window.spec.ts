import { type Page } from '@playwright/test';
import { expect, test } from '../fixtures';
import { loadApp } from './keyboard-helpers';
import { box, overlaps } from './layout-helpers';
import {
  selectProject,
  sessionRows,
  workstreamWithEndedSessions,
} from './workstream-helpers';

/**
 * A narrow window, as when the app is tiled beside an editor, gives the project
 * page its whole width: the sidebar goes above the page instead of beside it.
 * What is left is spent on what tells things apart. A session's title stays
 * readable and its agent gives way first; a long project name is cut off rather
 * than run under the Delete button; nothing scrolls sideways.
 */

/** Session titles long enough to be cut off in a narrow row. */
const TITLES = [
  'Review the architecture document for stale diagrams',
  'Verify the update flow end-to-end on a clean machine',
];

/** The least of a title that still reads as one: 6rem, a word or two. */
const READABLE_TITLE = 96;

/**
 * A project whose name is too long for a narrow header, with a workstream that
 * holds one stopped and one running session, each under a long title; selects
 * it and returns the workstream's card.
 */
async function openCrowdedProject(
  page: Page,
  request: Parameters<typeof workstreamWithEndedSessions>[0],
) {
  const created = await workstreamWithEndedSessions(
    request,
    'hs-ui-narrow-a-project-name-long-enough-to-reach-its-delete-button',
    'narrow',
    { ended: 1, running: 1 },
  );
  for (const [index, path] of created.paths.entries()) {
    const renamed = await request.patch(path, {
      data: { title: TITLES[index] },
    });
    expect(renamed.ok()).toBe(true);
  }
  await loadApp(page);
  await selectProject(page, created.projectPrefix);
  const card = page.getByRole('region', {
    name: `Workstream ${created.workstreamName}`,
  });
  await expect(card.getByTestId('session-title')).toHaveText(
    // Running sessions are listed before ended ones.
    [TITLES[1], TITLES[0]],
    { timeout: 15_000 },
  );
  return card;
}

for (const width of [560, 420]) {
  test(`a ${width}px window keeps the project page readable`, async ({
    page,
    request,
  }) => {
    await page.setViewportSize({ width, height: 800 });
    const card = await openCrowdedProject(page, request);
    const main = page.getByRole('main');

    // The sidebar is above the page, which has the window's width.
    const [sidebarBox, mainBox] = await Promise.all([
      box(page.getByRole('complementary')),
      box(main),
    ]);
    expect(sidebarBox.y + sidebarBox.height).toBeLessThanOrEqual(mainBox.y);
    expect(mainBox.width).toBe(width);

    // Every session title stays readable, and wider than the agent beside it.
    const rows = await sessionRows(card).all();
    expect(rows).toHaveLength(TITLES.length);
    for (const row of rows) {
      const [titleBox, agentBox] = await Promise.all([
        box(row.getByTestId('session-title')),
        box(row.getByText('Claude Code', { exact: true })),
      ]);
      expect(titleBox.width).toBeGreaterThanOrEqual(READABLE_TITLE);
      expect(titleBox.width).toBeGreaterThan(agentBox.width);
    }

    // The project's name is cut off before it reaches the Delete button.
    const heading = main.getByRole('heading', { level: 1 });
    const remove = main.getByRole('button', { name: /^Delete project / });
    expect(
      await heading.evaluate(
        (element) => element.scrollWidth > element.clientWidth,
      ),
    ).toBe(true);
    await expect(remove).toBeInViewport({ ratio: 1 });
    expect(overlaps(await box(heading), await box(remove))).toBe(false);

    // Nothing scrolls sideways: not the window, not the page inside it.
    const sideways = await main.evaluate((element) => {
      const scrollers = [
        element.ownerDocument.documentElement,
        element.parentElement,
      ];
      return scrollers.some(
        (scroller) => scroller && scroller.scrollWidth > scroller.clientWidth,
      );
    });
    expect(sideways).toBe(false);
  });
}

test('the sidebar stays beside the project page above the breakpoint', async ({
  page,
  request,
}) => {
  await page.setViewportSize({ width: 700, height: 800 });
  await openCrowdedProject(page, request);
  const [sidebarBox, mainBox] = await Promise.all([
    box(page.getByRole('complementary')),
    box(page.getByRole('main')),
  ]);
  expect(sidebarBox.x + sidebarBox.width).toBeLessThanOrEqual(mainBox.x);
  expect(sidebarBox.width).toBe(256);
});
