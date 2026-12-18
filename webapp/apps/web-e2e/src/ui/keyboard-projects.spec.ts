import { type Page } from '@playwright/test';
import { expect, test } from '../fixtures';
import { loadApp } from './keyboard-helpers';
import { selectEmptyProject, selectProject } from './workstream-helpers';

/**
 * The sidebar's projects as one keyboard-driven list: Tab stops on it once, at
 * the selected project, and the arrows select its neighbours.
 */

const sidebar = (page: Page) =>
  page.getByRole('navigation', { name: 'Projects' });

const entry = (page: Page, name: string) =>
  sidebar(page).getByRole('button', { name: new RegExp(name) });

// Two of the demo's projects, which come first and which no test deletes:
// other tests add and delete theirs meanwhile, but only ever below these.
test('Up selects the project above and shows it, with focus still in the list', async ({
  page,
}) => {
  const selected = 'acme-webshop';
  await loadApp(page);
  await selectProject(page, selected);
  const heading = page.getByRole('heading', { level: 1, name: selected });
  const above = entry(page, ' homeshell \\d+ workstreams');

  await entry(page, selected).focus();
  await page.keyboard.press('ArrowUp');

  await expect(above).toBeFocused();
  await expect(above).toHaveAttribute('aria-current', 'true');
  await expect(entry(page, selected)).not.toHaveAttribute('aria-current');
  await expect(heading).toHaveCount(0);

  await page.keyboard.press('ArrowDown');
  await expect(entry(page, selected)).toBeFocused();
  await expect(entry(page, selected)).toHaveAttribute('aria-current', 'true');
  await expect(heading).toBeVisible();
});

test('Tab stops in the project list once, on the selected project', async ({
  page,
  request,
}) => {
  const selected = await selectEmptyProject(
    page,
    request,
    'hs-ui-kbd-projects-',
  );

  await page.getByRole('button', { name: 'Add project' }).focus();
  await page.keyboard.press('Tab');
  await expect(entry(page, selected)).toBeFocused();

  await page.keyboard.press('Tab');
  await expect(sidebar(page).locator(':focus')).toHaveCount(0);
  await page.keyboard.press('Shift+Tab');
  await expect(entry(page, selected)).toBeFocused();
});
