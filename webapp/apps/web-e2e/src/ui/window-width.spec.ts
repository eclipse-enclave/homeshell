import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { type Locator } from '@playwright/test';
import { expect, test } from '../fixtures';
import { disposeIsolatedDaemons, isolatedDaemon } from '../isolated-daemon';
import { withSettingsLock } from '../settings-lock';
import { browserServer } from './browser-server';
import { loadApp } from './keyboard-helpers';
import {
  bottom,
  box,
  inside,
  near,
  overflows,
  overlaps,
  right,
  scrollsSideways,
} from './layout-helpers';
import {
  selectProject,
  sessionRows,
  workstreamWithEndedSessions,
} from './workstream-helpers';

/**
 * How the pages spend the window's width, from very wide to very narrow. Each
 * test loads its page once and resizes the window, since the layout is CSS.
 */

const boxes = (...locators: Locator[]) => Promise.all(locators.map(box));

test('the settings page is a centred column with its buttons at the fields’ edge', async ({
  page,
}) => {
  // Wider than 2:1, the shape the page used to come apart at.
  await page.setViewportSize({ width: 2400, height: 800 });
  await page.goto('/#!/settings/workstreams');
  const detail = page.getByRole('region', { name: 'Workstreams' });
  const [main, categories, close, reset, fields] = await boxes(
    page.getByRole('main'),
    page.getByRole('navigation', { name: 'Settings categories' }),
    page.getByRole('button', { name: 'Close' }),
    detail.getByRole('button', { name: 'Reset', exact: true }),
    detail.getByRole('group'),
  );

  expect(near(right(close), right(fields))).toBe(true);
  expect(near(right(reset), right(fields))).toBe(true);
  // Really a column, not the full width with a margin, and the same on each side.
  const gutter = categories.x - main.x;
  expect(gutter).toBeGreaterThan(200);
  expect(near(gutter, right(main) - right(close))).toBe(true);
});

test('an Open-with row gives the command a line of its own', async ({ page }) => {
  /** A realistic command, 40 characters long. */
  const COMMAND = 'code --new-window . >/dev/null 2>&1 &&:;';
  const PLACEHOLDER = 'System default terminal';
  const command = (row: Locator) => row.getByLabel(/^Command of entry/);
  const label = (row: Locator) => row.getByLabel(/^Label of entry/);
  const terminal = (row: Locator) => row.getByLabel(/in a terminal$/);

  /** Whether the input shows all of `text` at once, measured in its own font. */
  const shows = (input: Locator, text: string) =>
    input.evaluate((element, measured) => {
      // The e2e project has no DOM types, so the page is reached through the element.
      const page = element.ownerDocument;
      const style = page.defaultView?.getComputedStyle(element);
      const context = page.createElement('canvas').getContext('2d');
      if (!style || !context) throw new Error('cannot measure text');
      context.font = style.font;
      const room =
        element.clientWidth -
        parseFloat(style.paddingLeft) -
        parseFloat(style.paddingRight);
      return context.measureText(measured).width <= room;
    }, text);

  // The added row gets no label, so it stays local and nothing is written. The
  // lock is still held: another test's write would replace the panel's draft.
  await withSettingsLock(async () => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await page.goto('/#!/settings/open-with');
    const panel = page.getByRole('region', { name: 'Open with' });
    const rows = panel
      .getByRole('list', { name: 'Open with entries' })
      .getByRole('listitem');
    const defaultRow = rows.first();
    const badge = defaultRow.getByText('default');
    await expect(badge).toBeVisible();
    await panel.getByRole('button', { name: 'Add entry' }).click();
    const added = rows.last();
    await command(added).fill(COMMAND);
    await expect(added.getByText('unsaved')).toBeVisible();
    const remove = added.getByRole('button', { name: /^Delete/ });

    const controls = (row: Locator) =>
      boxes(label(row), terminal(row), command(row));
    const [badgeBox, removeBox] = await boxes(badge, remove);
    const [, , wideCommand] = await controls(added);
    // The command is as wide as the row's controls together (24rem at least),
    // and the rows' trailing slots end where it does.
    expect(wideCommand.width).toBeGreaterThanOrEqual(384);
    expect(near(right(badgeBox), right(wideCommand))).toBe(true);
    expect(near(right(removeBox), right(wideCommand))).toBe(true);

    for (const width of [1440, 480]) {
      await page.setViewportSize({ width, height: 800 });
      // Rows line up however they end (the narrow window leaves the "unsaved"
      // pill no slack to sit in), with the command under the label.
      const [first, second] = await Promise.all([
        controls(defaultRow),
        controls(added),
      ]);
      first.forEach((control, i) => {
        expect(near(control.x, second[i].x)).toBe(true);
        expect(near(control.width, second[i].width)).toBe(true);
      });
      const [labelBox, , commandBox] = second;
      expect(commandBox.y).toBeGreaterThanOrEqual(bottom(labelBox));
      expect(near(commandBox.x, labelBox.x)).toBe(true);

      // The command and the placeholder can be read whole.
      await expect(command(defaultRow)).toHaveAttribute(
        'placeholder',
        PLACEHOLDER,
      );
      expect(await shows(command(defaultRow), PLACEHOLDER)).toBe(true);
      expect(await shows(command(added), COMMAND)).toBe(true);
    }
    // In the narrow window the row still holds all of its controls.
    for (const [row, ...parts] of [
      [defaultRow, command(defaultRow), label(defaultRow), terminal(defaultRow), badge],
      [added, command(added), label(added), terminal(added), added.getByText('unsaved'), remove],
    ]) {
      const rowBox = await box(row);
      for (const part of await boxes(...parts)) {
        expect(inside(part, rowBox)).toBe(true);
      }
    }
    expect(await scrollsSideways(panel)).toBe(false);
  });
});

test('a narrow window puts the sidebar above a readable project page', async ({
  page,
  request,
}) => {
  /** Session titles long enough to be cut off in a narrow row. */
  const TITLES = [
    'Review the architecture document for stale diagrams',
    'Verify the update flow end-to-end on a clean machine',
  ];
  const created = await workstreamWithEndedSessions(
    request,
    'hs-ui-narrow-a-project-name-long-enough-to-reach-its-delete-button',
    'narrow',
    { ended: 1, running: 1 },
  );
  for (const [index, path] of created.paths.entries()) {
    const renamed = await request.patch(path, { data: { title: TITLES[index] } });
    expect(renamed.ok()).toBe(true);
  }
  // Just above the breakpoint the sidebar is still beside the page.
  await page.setViewportSize({ width: 700, height: 800 });
  await loadApp(page);
  await selectProject(page, created.projectPrefix);
  const card = page.getByRole('region', {
    name: `Workstream ${created.workstreamName}`,
  });
  // Running sessions are listed before ended ones.
  await expect(card.getByTestId('session-title')).toHaveText(
    [TITLES[1], TITLES[0]],
    { timeout: 15_000 },
  );
  const sidebar = page.getByRole('complementary');
  const main = page.getByRole('main');
  let [sidebarBox, mainBox] = await boxes(sidebar, main);
  expect(sidebarBox.width).toBe(256);
  expect(right(sidebarBox)).toBeLessThanOrEqual(mainBox.x);

  await page.setViewportSize({ width: 420, height: 800 });
  [sidebarBox, mainBox] = await boxes(sidebar, main);
  expect(bottom(sidebarBox)).toBeLessThanOrEqual(mainBox.y);
  expect(mainBox.width).toBe(420);

  // Every title stays readable (6rem), and wider than the agent beside it.
  for (const row of await sessionRows(card).all()) {
    const [title, agent] = await boxes(
      row.getByTestId('session-title'),
      row.getByText('Claude Code', { exact: true }),
    );
    expect(title.width).toBeGreaterThanOrEqual(96);
    expect(title.width).toBeGreaterThan(agent.width);
  }

  // The project's name is cut off before it reaches the Delete button.
  const heading = main.getByRole('heading', { level: 1 });
  const remove = main.getByRole('button', { name: /^Delete project / });
  expect(await overflows(heading)).toBe(true);
  await expect(remove).toBeInViewport({ ratio: 1 });
  expect(overlaps(await box(heading), await box(remove))).toBe(false);
  expect(await scrollsSideways(main.locator('..'))).toBe(false);
});

test('the add-project form shows the whole path at any width', async ({ page }) => {
  /** About 60 characters, as a path to a checkout tends to be. */
  const LONG_PATH = '/tmp/hs-uxrepo/a-fairly-long-directory-name/my-sample-project';
  /** The form's padding and border on one side (0.6rem + 1px), rounded up. */
  const INSET = 12;

  await page.setViewportSize({ width: 1280, height: 800 });
  await loadApp(page);
  const sidebar = page.getByRole('complementary');
  await sidebar.getByRole('button', { name: 'Add project' }).click();
  const form = page.getByRole('form', { name: 'Add project' });
  const path = form.getByRole('textbox', { name: 'Path' });
  const browse = form.getByRole('button', { name: 'Browse' });
  const fullPath = form.getByTestId('full-path');

  /** The path is under its box in full, wrapped inside the form. */
  const expectFullPathShown = async () => {
    await expect(fullPath).toHaveText(LONG_PATH);
    expect(await overflows(path)).toBe(true);
    expect(await overflows(fullPath)).toBe(false);
    const [formBox, fullBox] = await boxes(form, fullPath);
    expect(fullBox.x).toBeGreaterThanOrEqual(formBox.x);
    expect(right(fullBox)).toBeLessThanOrEqual(right(formBox));
  };

  // In the 16rem sidebar the box spans the form, with Browse under it.
  let [formBox, pathBox, browseBox] = await boxes(form, path, browse);
  expect(pathBox.x - formBox.x).toBeLessThanOrEqual(INSET);
  expect(right(formBox) - right(pathBox)).toBeLessThanOrEqual(INSET);
  expect(browseBox.y).toBeGreaterThanOrEqual(bottom(pathBox));
  // A path that fits is not said twice; one that does not is shown in full.
  await path.fill('/tmp');
  await expect(fullPath).toHaveCount(0);
  await path.fill(LONG_PATH);
  await expectFullPathShown();

  // Above the page the form is wide: Browse is beside the box and the two
  // span the form, which now holds the path, so it is not repeated.
  await page.setViewportSize({ width: 620, height: 800 });
  await expect(fullPath).toHaveCount(0);
  [formBox, pathBox, browseBox] = await boxes(form, path, browse);
  expect(browseBox.x).toBeGreaterThanOrEqual(right(pathBox));
  expect(browseBox.y).toBeLessThan(bottom(pathBox));
  expect(right(formBox) - right(browseBox)).toBeLessThanOrEqual(INSET);
  expect(pathBox.width).toBeGreaterThan(formBox.width / 2);

  // Narrower still the path is cut off again, and shown in full again.
  await page.setViewportSize({ width: 420, height: 800 });
  await expectFullPathShown();
  expect(await scrollsSideways(sidebar)).toBe(false);
  // Scrolling to it leaves a fraction of a pixel under the stacked sidebar's
  // border, hence not a ratio of 1.
  const submit = form.getByRole('button', { name: 'Add', exact: true });
  await submit.scrollIntoViewIfNeeded();
  await expect(submit).toBeInViewport({ ratio: 0.95 });
});

test.describe('with no projects', () => {
  test.afterEach(disposeIsolatedDaemons);

  test('the empty page offers Add project, which opens the form on its path', async ({
    page,
  }) => {
    // The shared daemon is seeded with projects; this one starts with none.
    const daemon = isolatedDaemon('first-run', {
      env: { HOMESHELL_UPDATE_BASE_URL: 'http://127.0.0.1:9/' },
    });
    await daemon.start();
    const browser = await browserServer(daemon);
    try {
      await page.goto(browser.url);
      const main = page.getByRole('main');
      await expect(main.getByText('No projects yet')).toBeVisible();
      await main.getByRole('button', { name: 'Add project' }).click();
      const form = page.getByRole('form', { name: 'Add project' });
      const path = form.getByRole('textbox', { name: 'Path' });
      await expect(path).toBeFocused();

      // Adding a project through it replaces the empty page with the project's.
      const dir = join(daemon.homeDir, 'first-project');
      mkdirSync(dir);
      await path.fill(dir);
      await form.getByRole('button', { name: 'Add', exact: true }).click();
      await expect(
        main.getByRole('heading', { level: 1, name: 'first-project' }),
      ).toBeVisible();
    } finally {
      await page.close();
      await browser.close();
    }
  });
});
