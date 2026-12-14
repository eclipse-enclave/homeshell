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
