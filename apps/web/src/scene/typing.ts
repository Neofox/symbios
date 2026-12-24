/**
 * What a creature at its machine does with its paws, and what comes up on the screen from it, laid out in
 * time. The paws (render/clips.ts) and the screen (render/desk.ts) go by the same strokes, so that a row
 * grows while they strike. It depends on nothing but the world's time: a late viewer, a seek and a pause
 * all see the right moment. The rows are only the look of a text. What it really types is in the panel.
 */

/** Seconds of one round: it types, reads what came, and types again. */
export const ROUND = 14;
/** When it types a row, in seconds of the round. It looks at the screen in between. */
export const BURSTS = [[0.4, 2.2], [2.8, 4.1], [7.6, 9.9], [10.5, 11.8]] as const;
/** When the machine writes a row by itself, at once. */
const ANSWERS = [4.6, 4.8, 5, 12.4] as const;

/** Seconds between two strokes, at least and at most. */
const QUICK = 0.11, SLOW = 0.2;

export interface Stroke {
  /** Seconds into the round. */
  readonly at: number;
  readonly paw: "left" | "right";
  /** How far from the middle of its half of the keys, from -1 to 1. */
  readonly aside: number;
}

/** A number from 0 to 1 that belongs to these two, and always the same one. */
export function chance(a: number, b: number): number {
  const s = Math.sin(a * 127.1 + b * 311.7) * 43758.5453;
  return s - Math.floor(s);
}

/** Every stroke of a round, in their order. Mostly the paws take turns. */
export const STROKES: readonly Stroke[] = BURSTS.flatMap(([from, to], burst) => {
  const strokes: Stroke[] = [];
  let right = burst % 2 === 0;
  for (let at = from, i = 0; at < to; at += QUICK + (SLOW - QUICK) * chance(burst, i), i++) {
    strokes.push({ at, paw: right ? "right" : "left", aside: 2 * chance(burst + 9, i) - 1 });
    if (chance(burst + 19, i) > 0.2) right = !right;
  }
  return strokes;
});

export interface Row {
  /** Another one for each row that ever was: what it looks like comes from this alone. */
  readonly key: number;
  /** The creature typed it. The others are the machine's. */
  readonly typed: boolean;
  /** How much of it stands there, from 0 to 1. */
  readonly share: number;
}

const ROWS = [
  ...BURSTS.map(([from, to]) => ({ from, to, typed: true })),
  ...ANSWERS.map((from) => ({ from, to: from, typed: false })),
].sort((a, b) => a.from - b.from);

/** The last rows on the screen, the newest last: at most `most` of them. */
export function rowsAt(seconds: number, most: number): Row[] {
  const rows: Row[] = [];
  const round = Math.floor(seconds / ROUND);
  for (let r = round; rows.length < most && r >= round - Math.ceil(most / ROWS.length); r--) {
    for (let i = ROWS.length - 1; i >= 0 && rows.length < most; i--) {
      const { from, to, typed } = ROWS[i]!, t = seconds - r * ROUND;
      if (t < from) continue;
      rows.unshift({ key: r * ROWS.length + i, typed, share: t >= to ? 1 : (t - from) / (to - from) });
    }
  }
  return rows;
}
