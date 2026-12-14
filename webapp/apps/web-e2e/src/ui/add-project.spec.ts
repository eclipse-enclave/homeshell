import { mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { expect, test } from '../fixtures';
import { disposeIsolatedDaemons, isolatedDaemon } from '../isolated-daemon';
import { browserServer } from './browser-server';
import { loadApp } from './keyboard-helpers';
import { box } from './layout-helpers';

/**
 * Adding a project, the first thing a new user does.
 *
 * The page that says there are no projects offers the button that adds one.
 * The form sits in the sidebar, which is narrow beside the page: there its path
 * box takes the form's whole width, with Browse under it. Below the width at
 * which the sidebar goes above the page the form is wide, and Browse stays
 * beside the box, so the form is no taller in the sidebar's capped height.
 * At any width, a path still too long for the box is shown in full below it:
 * the path is the one thing the form needs, and it has to be checkable by eye.
 */

/** About 60 characters, as a path to a checkout tends to be. */
const LONG_PATH = '/tmp/hs-uxrepo/a-fairly-long-directory-name/my-sample-project';

/** The form's padding and border on one side (0.6rem + 1px), with a pixel of rounding. */
const FORM_INSET = 12;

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

      const add = main.getByRole('button', { name: 'Add project' });
      await expect(add).toBeEnabled();
      await add.click();
      const form = page.getByRole('form', { name: 'Add project' });
      const path = form.getByRole('textbox', { name: 'Path' });
      await expect(path).toBeFocused();

      // Backing out gives focus back to the button that opened the form.
      await page.keyboard.press('Escape');
      await expect(form).toBeHidden();
      await expect(add).toBeFocused();

      // Adding a project through it replaces the empty page with the project's.
      const dir = join(daemon.homeDir, 'first-project');
      mkdirSync(dir);
      await add.click();
      await path.fill(dir);
      await form.getByRole('button', { name: 'Add', exact: true }).click();
      await expect(
        main.getByRole('heading', { level: 1, name: 'first-project' }),
      ).toBeVisible();
      await expect(main.getByText('No projects yet')).toBeHidden();
    } finally {
      await page.close();
      await browser.close();
    }
  });
});

for (const width of [1280, 560, 420]) {
  test(`a long path can be read in full in a ${width}px window`, async ({
    page,
  }) => {
    await page.setViewportSize({ width, height: 800 });
    await loadApp(page);
    const sidebar = page.getByRole('complementary');
    await sidebar.getByRole('button', { name: 'Add project' }).click();
    const form = page.getByRole('form', { name: 'Add project' });
    const path = form.getByRole('textbox', { name: 'Path' });
    const fullPath = form.getByTestId('full-path');

    const [formBox, pathBox, browseBox] = await Promise.all([
      box(form),
      box(path),
      box(form.getByRole('button', { name: 'Browse' })),
    ]);
    const formRight = formBox.x + formBox.width;
    const pathRight = pathBox.x + pathBox.width;
    expect(pathBox.x - formBox.x).toBeLessThanOrEqual(FORM_INSET);
    if (width === 1280) {
      // Beside the page: the box spans the form, and Browse sits under it.
      expect(formRight - pathRight).toBeLessThanOrEqual(FORM_INSET);
      expect(browseBox.y).toBeGreaterThanOrEqual(pathBox.y + pathBox.height);
    } else {
      // Above the page: Browse is beside the box, and the two span the form.
      expect(browseBox.x).toBeGreaterThanOrEqual(pathRight);
      expect(browseBox.y).toBeLessThan(pathBox.y + pathBox.height);
      expect(
        formRight - (browseBox.x + browseBox.width),
      ).toBeLessThanOrEqual(FORM_INSET);
      expect(pathBox.width).toBeGreaterThan(formBox.width / 2);
    }

    // A path that fits is not said twice.
    await path.fill('/tmp');
    await expect(fullPath).toHaveCount(0);

    await path.fill(LONG_PATH);
    if (width === 1280) {
      // The sidebar is 16rem here: the box cannot hold the path.
      expect(
        await path.evaluate((input) => input.scrollWidth > input.clientWidth),
      ).toBe(true);
    }
    const cutOff = await path.evaluate(
      (input) => input.scrollWidth > input.clientWidth,
    );
    if (cutOff) {
      // Then all of it is under the box, wrapped inside the form.
      await expect(fullPath).toHaveText(LONG_PATH);
      const fullBox = await box(fullPath);
      expect(fullBox.x).toBeGreaterThanOrEqual(formBox.x);
      expect(fullBox.x + fullBox.width).toBeLessThanOrEqual(
        formBox.x + formBox.width,
      );
      expect(
        await fullPath.evaluate(
          (element) => element.scrollWidth <= element.clientWidth,
        ),
      ).toBe(true);
    } else {
      await expect(fullPath).toHaveCount(0);
    }

    // Nothing scrolls sideways, and the form's own buttons can be reached.
    expect(
      await sidebar.evaluate(
        (element) =>
          element.scrollWidth > element.clientWidth ||
          element.ownerDocument.documentElement.scrollWidth >
            element.ownerDocument.documentElement.clientWidth,
      ),
    ).toBe(false);
    // Scrolling to it leaves a fraction of a pixel under the stacked
    // sidebar's border, hence not a ratio of 1.
    const submit = form.getByRole('button', { name: 'Add', exact: true });
    await submit.scrollIntoViewIfNeeded();
    await expect(submit).toBeInViewport({ ratio: 0.95 });
  });
}

test('the full path follows the box as the window changes width', async ({
  page,
}) => {
  // Wide enough at 620px (stacked sidebar) to hold the path; not at 1280px.
  await page.setViewportSize({ width: 620, height: 800 });
  await loadApp(page);
  await page
    .getByRole('complementary')
    .getByRole('button', { name: 'Add project' })
    .click();
  const form = page.getByRole('form', { name: 'Add project' });
  const path = form.getByRole('textbox', { name: 'Path' });
  await path.fill(LONG_PATH);
  expect(
    await path.evaluate((input) => input.scrollWidth <= input.clientWidth),
  ).toBe(true);
  await expect(form.getByTestId('full-path')).toHaveCount(0);

  await page.setViewportSize({ width: 1280, height: 800 });
  await expect(form.getByTestId('full-path')).toHaveText(LONG_PATH);
});
