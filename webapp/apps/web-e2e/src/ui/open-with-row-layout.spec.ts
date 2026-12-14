import { type Locator, type Page } from '@playwright/test';
import { expect, test } from '../fixtures';
import { withSettingsLock } from '../settings-lock';
import { box } from './layout-helpers';

/**
 * How an Open-with row spends its width. The command is a shell line, so it
 * gets a line of its own across the row; the short controls (move, Label, "in
 * a terminal", the trailing slot) share the line above and sit at the same
 * place in every row, however the row ends.
 *
 * The added row is never given a label, so it stays local and nothing is
 * written. The lock is still held: another test's write would replace the
 * panel's draft and take that row with it.
 */

test.describe.configure({ mode: 'default' });

/** A realistic command, 40 characters long. */
const COMMAND = 'code --new-window . >/dev/null 2>&1 &&:;';

const PLACEHOLDER = 'System default terminal';

/** 24rem: room for a real shell line. */
const WIDE_COMMAND = 384;

/** Opens the category and adds a row holding only `COMMAND`. */
async function openWithUnsavedRow(page: Page) {
  await page.goto('/#!/settings/open-with');
  const panel = page.getByRole('region', { name: 'Open with' });
  await expect(panel).toBeVisible();
  const rows = panel
    .getByRole('list', { name: 'Open with entries' })
    .getByRole('listitem');
  await expect(rows.first().getByText('default')).toBeVisible();
  await panel.getByRole('button', { name: 'Add entry' }).click();
  const added = rows.last();
  await added.getByLabel(/^Command of entry/).fill(COMMAND);
  await expect(added.getByText('unsaved')).toBeVisible();
  return { defaultRow: rows.first(), added };
}

const command = (row: Locator) => row.getByLabel(/^Command of entry/);

/** Whether the input shows all of `text` at once, measured in its own font. */
function shows(input: Locator, text: string) {
  return input.evaluate((element, measured) => {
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
}

async function expectInside(inner: Locator, outer: Locator) {
  const [a, b] = await Promise.all([box(inner), box(outer)]);
  expect(a.x).toBeGreaterThanOrEqual(b.x);
  expect(a.x + a.width).toBeLessThanOrEqual(b.x + b.width);
  expect(a.y).toBeGreaterThanOrEqual(b.y);
  expect(a.y + a.height).toBeLessThanOrEqual(b.y + b.height);
}

test.describe('on a desktop window', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('the command has the row’s width and shows a whole shell line', async ({
    page,
  }) => {
    await withSettingsLock(async () => {
      const { defaultRow, added } = await openWithUnsavedRow(page);

      for (const row of [defaultRow, added]) {
        expect((await box(command(row))).width).toBeGreaterThanOrEqual(
          WIDE_COMMAND,
        );
        await expectInside(command(row), row);
      }
      expect(await shows(command(added), COMMAND)).toBe(true);
      // The default row has no command, so it shows the placeholder.
      await expect(command(defaultRow)).toHaveAttribute(
        'placeholder',
        PLACEHOLDER,
      );
      expect(await shows(command(defaultRow), PLACEHOLDER)).toBe(true);
    });
  });

  test('rows line up whether they end in the default badge, unsaved or Delete', async ({
    page,
  }) => {
    await withSettingsLock(async () => {
      const { defaultRow, added } = await openWithUnsavedRow(page);

      const controls = (row: Locator) =>
        Promise.all([
          box(row.getByLabel(/^Label of entry/)),
          box(row.getByLabel(/in a terminal$/)),
          box(command(row)),
        ]);
      const [first, second] = await Promise.all([
        controls(defaultRow),
        controls(added),
      ]);
      first.forEach((control, i) => {
        expect(Math.abs(control.x - second[i].x)).toBeLessThanOrEqual(1);
        expect(Math.abs(control.width - second[i].width)).toBeLessThanOrEqual(1);
      });

      // The command is below the label, starting where it starts.
      const [label, , commandBox] = second;
      expect(commandBox.y).toBeGreaterThanOrEqual(label.y + label.height);
      expect(Math.abs(commandBox.x - label.x)).toBeLessThanOrEqual(1);

      // The trailing slot ends at the command's right edge in both rows.
      const [badge, remove] = await Promise.all([
        box(defaultRow.getByText('default')),
        box(added.getByRole('button', { name: /^Delete/ })),
      ]);
      const right = commandBox.x + commandBox.width;
      expect(Math.abs(badge.x + badge.width - right)).toBeLessThanOrEqual(1);
      expect(Math.abs(remove.x + remove.width - right)).toBeLessThanOrEqual(1);
    });
  });
});

test.describe('in a narrow window', () => {
  test.use({ viewport: { width: 480, height: 800 } });

  test('the row keeps everything inside it and the command stays readable', async ({
    page,
  }) => {
    await withSettingsLock(async () => {
      const { defaultRow, added } = await openWithUnsavedRow(page);

      for (const row of [defaultRow, added]) {
        await expectInside(command(row), row);
        await expectInside(row.getByLabel(/^Label of entry/), row);
        await expectInside(row.getByLabel(/in a terminal$/), row);
      }
      await expectInside(defaultRow.getByText('default'), defaultRow);
      await expectInside(added.getByText('unsaved'), added);
      await expectInside(added.getByRole('button', { name: /^Delete/ }), added);

      expect(await shows(command(defaultRow), PLACEHOLDER)).toBe(true);
      expect(await shows(command(added), COMMAND)).toBe(true);
      // Nothing scrolls sideways.
      expect(
        await added.evaluate((element) => {
          const root = element.ownerDocument.documentElement;
          return root.scrollWidth <= root.clientWidth;
        }),
      ).toBe(true);
    });
  });
});
