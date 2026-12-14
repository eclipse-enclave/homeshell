import { type Locator } from '@playwright/test';
import { expect, test } from '../fixtures';

/**
 * How the settings page spends horizontal space.
 *
 * Unlike the project view (layout-width.spec.ts), whose cards put width to use,
 * a settings field is a label and a control and gains nothing past a readable
 * measure. The page is therefore one centred column: the category list and the
 * fields beside it. Its buttons sit on the right edge of that column, so on a
 * wide window they stay next to the settings they act on instead of travelling
 * to the far edge of the window.
 */

// Wider than 2:1, the shape the page used to come apart at.
test.use({ viewport: { width: 2400, height: 800 } });

interface Edges {
  left: number;
  right: number;
}

async function edgesOf(locator: Locator): Promise<Edges> {
  const box = await locator.boundingBox();
  if (!box) throw new Error('element has no box');
  return { left: box.x, right: box.x + box.width };
}

test('the settings buttons end where the fields end on a wide window', async ({
  page,
}) => {
  await page.goto('/#!/settings/workstreams');
  await expect(
    page.getByRole('heading', { level: 1, name: 'Settings' }),
  ).toBeVisible();

  const detail = page.getByRole('region', { name: 'Workstreams' });
  const [close, reset, fields] = await Promise.all([
    edgesOf(page.getByRole('button', { name: 'Close' })),
    edgesOf(detail.getByRole('button', { name: 'Reset', exact: true })),
    edgesOf(detail.getByRole('group')),
  ]);

  // The rule is a shared right edge, so a pixel of rounding is all the slack.
  expect(Math.abs(close.right - fields.right)).toBeLessThanOrEqual(1);
  expect(Math.abs(reset.right - fields.right)).toBeLessThanOrEqual(1);
});

test('the settings column is centred on a wide window', async ({ page }) => {
  await page.goto('/#!/settings/workstreams');
  await expect(
    page.getByRole('heading', { level: 1, name: 'Settings' }),
  ).toBeVisible();

  const [main, categories, close] = await Promise.all([
    edgesOf(page.getByRole('main')),
    edgesOf(page.getByRole('navigation', { name: 'Settings categories' })),
    edgesOf(page.getByRole('button', { name: 'Close' })),
  ]);

  const leftGutter = categories.left - main.left;
  const rightGutter = main.right - close.right;
  // Really a column, not the full width with a margin, and the same on each side.
  expect(leftGutter).toBeGreaterThan(200);
  expect(Math.abs(leftGutter - rightGutter)).toBeLessThanOrEqual(1);
});
