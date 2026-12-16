import { type Locator } from '@playwright/test';

/**
 * Bounding boxes for the layout specs, which assert where things sit rather
 * than how they look. A helper module, not a spec (see workstream-helpers.ts).
 */
export async function box(locator: Locator) {
  const bounds = await locator.boundingBox();
  if (!bounds) throw new Error('element has no box');
  return bounds;
}

export type Box = Awaited<ReturnType<typeof box>>;

export function overlaps(a: Box, b: Box) {
  return (
    a.x < b.x + b.width &&
    b.x < a.x + a.width &&
    a.y < b.y + b.height &&
    b.y < a.y + a.height
  );
}

export const right = (b: Box) => b.x + b.width;
export const bottom = (b: Box) => b.y + b.height;

/** Whether two numbers are the same but for a pixel of rounding. */
export const near = (a: number, b: number) => Math.abs(a - b) <= 1;

export function inside(inner: Box, outer: Box) {
  return (
    inner.x >= outer.x &&
    right(inner) <= right(outer) &&
    inner.y >= outer.y &&
    bottom(inner) <= bottom(outer)
  );
}

/** Whether the element's content is wider than the element shows. */
export function overflows(locator: Locator) {
  return locator.evaluate((element) => element.scrollWidth > element.clientWidth);
}

/** Whether the window, or the element given, scrolls sideways. */
export function scrollsSideways(locator: Locator) {
  return locator.evaluate((element) =>
    [element, element.ownerDocument.documentElement].some(
      (scroller) => scroller.scrollWidth > scroller.clientWidth,
    ),
  );
}
