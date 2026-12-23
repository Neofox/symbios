import { expect, it } from "vitest";
import { BURSTS, ROUND, rowsAt, STROKES } from "./typing.ts";

it("strikes only within its rows, with both paws, and never faster than a paw comes up again", () => {
  expect(STROKES.every(({ at }) => BURSTS.some(([from, to]) => at >= from && at < to))).toBe(true);
  for (const paw of ["left", "right"] as const) {
    const mine = STROKES.filter((s) => s.paw === paw);
    expect(mine.length).toBeGreaterThan(10);
    for (let i = 1; i < mine.length; i++) expect(mine[i]!.at - mine[i - 1]!.at).toBeGreaterThan(0.1);
  }
  // It leaves time to read.
  expect(BURSTS.reduce((s, [from, to]) => s + to - from, 0)).toBeLessThan(ROUND * 0.6);
});

it("writes a row while it types it, and keeps the last rows in their order", () => {
  const [from, to] = BURSTS[0]!, t = 5 * ROUND;
  const half = rowsAt(t + (from + to) / 2, 5), done = rowsAt(t + to, 5);
  expect(half).toHaveLength(5);
  expect(half.at(-1)).toMatchObject({ typed: true });
  expect(half.at(-1)!.share).toBeCloseTo(0.5, 9);
  expect(done.at(-1)).toEqual({ ...half.at(-1)!, share: 1 });
  for (let s = 0; s < 3 * ROUND; s += 0.3) {
    const rows = rowsAt(t + s, 5);
    rows.forEach((r, i) => { if (i) expect(r.key).toBe(rows[i - 1]!.key + 1); });
    expect(rows.slice(0, -1).every((r) => r.share === 1)).toBe(true);
  }
});

it("has a full screen from the first moment of a world, and tells the same moment the same way", () => {
  expect(rowsAt(0, 5)).toHaveLength(5);
  expect(rowsAt(1234.5, 5)).toEqual(rowsAt(1234.5, 5));
});
