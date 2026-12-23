import type { Activity, BlockPos, Slug, Vec3, WorldEvent } from "@symbios/contracts";

/**
 * A cast of the fishing line laid out in time, for whoever draws it (render/tackle.ts, render/creature.ts)
 * and whoever sounds it (dev/splash.ts). It depends on nothing but the world's time, what the creature
 * does then and how its last cast ended, so a late viewer, a seek and a pause all see the right moment.
 *
 * Nobody knows before a cast is over whether something bites. So the line is drawn in after its end, and
 * the next cast, which has often begun by then, is thrown when that is done.
 */

/** Seconds from the start of a throw: the rod is back, the float leaves it, the rod is down, the float lands. */
const BACK = 0.5, LEAVES = 0.62, DOWN = 0.8, LANDS = 1.3, SETTLED = 1.4;
/** Seconds from the end of a cast: an empty line hangs from the rod again. */
const EMPTY = 1.4;
/** With something on it: the float is pulled under, comes out, the catch hangs still, and is put away. */
const TUGS = 0.45, OUT = 1.15, STOWS = 3, CAUGHT = 3.4;
/** So long after an empty cast the creature sits on, in case that it throws again. After a catch it has had the time already. */
const STAYS = 2.6;
/** Degrees over the waiting rod, and under it. */
const THROWN = 66, DIPPED = -13, DRAWN = 22, PULLED = 32, SHOWN = 16;
/** Seconds between two small rings around the waiting float, and how long one is seen. */
const RIPPLES = 4.3;
export const RIPPLE_LIFE = 2.4;

/** The end of a cast, as the world told it. */
export interface DrawnIn {
  readonly key: string;
  /** Simulated milliseconds. */
  readonly at: number;
  readonly cell: BlockPos;
  readonly itemType: Slug | undefined;
}

/** A place on the water that something broke: when, in seconds before now, and how much. */
export interface Splash {
  /** Another one for each splash. */
  readonly key: string;
  readonly age: number;
  /** 1 for a float that lands, and more for a catch that comes out. */
  readonly size: number;
}

/** What there is to see of a cast at one moment. */
export interface Cast {
  /** The command of the cast that is seen now. */
  readonly key: string;
  /** Degrees that the rod is raised over the place where it waits. */
  readonly lift: number;
  /** Where the float is between the rod's tip (0) and the water (1), and how high over that way it flies, in metres. */
  readonly out: number;
  readonly arc: number;
  /** How loose the line hangs: 0 is taut. */
  readonly slack: number;
  /** Metres that the float is pulled under the water. */
  readonly under: number;
  /** Seconds that the float has been on the water, while it waits there. */
  readonly afloat: number | undefined;
  /** What hangs on the line, how much of its size is left, and the seconds since it came out of the water. */
  readonly caught: { readonly itemType: Slug; readonly size: number; readonly age: number } | undefined;
  readonly splash: Splash | undefined;
  /** Rings that go out from the float: their age in seconds, and how large they get. */
  readonly rings: readonly { readonly age: number; readonly size: number }[];
}

/** From 0 at `a` to 1 at `b`, gently at both ends. */
function ease(t: number, a: number, b: number): number {
  const x = Math.min(1, Math.max(0, (t - a) / (b - a)));
  return x * x * (3 - 2 * x);
}
const share = (t: number, a: number, b: number) => Math.min(1, Math.max(0, (t - a) / (b - a)));

/** The last cast of `actor` that was over at `simMillis`. The stream can know the end some moments before it is drawn. */
export function lastDrawnIn(events: readonly WorldEvent[], actor: string, simMillis: number): DrawnIn | undefined {
  for (let i = events.length - 1; i >= 0; i--) {
    const e = events[i]!;
    if (e.payload.type === "fished" && e.actorId === actor && e.simMillis <= simMillis) {
      return { key: e.correlationId ?? String(e.seq), at: e.simMillis, cell: e.payload.cell, itemType: e.payload.itemType };
    }
  }
  return undefined;
}

const takes = (d: DrawnIn) => (d.itemType ? CAUGHT : EMPTY) * 1000;

/**
 * Whether the creature that does nothing now sits on where it fished: its last cast ended just before,
 * and the next one is about to begin.
 */
export const lingers = (last: DrawnIn, simMillis: number): boolean => simMillis - last.at < Math.max(takes(last), STAYS * 1000);

/** Whether the line of the last cast is still being drawn in, although the next one may have begun. */
export const drawsIn = (last: DrawnIn, simMillis: number): boolean => simMillis - last.at < takes(last);

/** What there is to see of a cast that the creature performs, or of the last one while it `lingers`. */
export function castAt(activity: Activity, last: DrawnIn | undefined, simMillis: number, stepMillis: number): Cast {
  if (last && drawsIn(last, simMillis)) return drawingIn(last, (simMillis - last.at) / 1000);
  if (last?.key === activity.commandId) return hanging(last.key);
  const began = Math.max(activity.startedTick * stepMillis, last ? last.at + takes(last) : -Infinity);
  return thrown(activity.commandId, Math.max(0, simMillis - began) / 1000);
}

const hanging = (key: string): Cast => ({ key, lift: 0, out: 0, arc: 0, slack: 0, under: 0, afloat: undefined, caught: undefined, splash: undefined, rings: [] });

function thrown(key: string, t: number): Cast {
  const lift = t < BACK ? THROWN * ease(t, 0, BACK) : t < DOWN ? THROWN + (DIPPED - THROWN) * ease(t, BACK, DOWN) : DIPPED * (1 - ease(t, DOWN, SETTLED));
  const out = share(t, LEAVES, LANDS);
  if (t < LANDS) return { ...hanging(key), lift, out, arc: 3.4 * out * (1 - out), slack: 0.25 * out };
  const afloat = t - LANDS;
  // One ring when it lands and another right after it, then a small one now and then.
  const rings = [{ age: afloat, size: 1 }, { age: afloat - 0.3, size: 0.7 }, { age: afloat < RIPPLES ? -1 : afloat % RIPPLES, size: 0.45 }];
  return {
    ...hanging(key), lift, out: 1, slack: 0.25 + 0.75 * ease(t, LANDS, LANDS + 1.2), afloat,
    splash: { key: `${key} in`, age: afloat, size: 1 }, rings: rings.filter((r) => r.age >= 0 && r.age < RIPPLE_LIFE),
  };
}

function drawingIn({ key, itemType }: DrawnIn, t: number): Cast {
  const pulls = itemType ? TUGS : 0, there = itemType ? OUT : EMPTY - 0.2;
  // Along the water first, then up: the arc hangs under the straight way.
  const out = 1 - ease(t, pulls, there);
  const from = { ...hanging(key), out, slack: 1 - ease(t, 0, 0.3), arc: -0.9 * out * (1 - out) };
  if (!itemType) return { ...from, lift: DRAWN * (ease(t, 0, 0.7) - ease(t, 0.8, EMPTY)), rings: t < RIPPLE_LIFE ? [{ age: t, size: 0.6 }] : [] };
  const age = t - pulls;
  return {
    ...from,
    lift: DIPPED * ease(t, 0, 0.15) * (1 - ease(t, 0.3, TUGS)) + PULLED * ease(t, 0.3, 0.95) + (SHOWN - PULLED) * ease(t, 1.1, 1.9) - SHOWN * ease(t, STOWS, CAUGHT),
    // Two short tugs.
    under: t < TUGS ? 0.17 * Math.sin((Math.PI * 2 * t) / TUGS) ** 2 : 0,
    caught: age >= 0 ? { itemType, size: 1 - ease(t, STOWS, STOWS + 0.3), age } : undefined,
    splash: age >= 0 ? { key: `${key} out`, age, size: 1.7 } : { key: `${key} tug`, age: t, size: 0.8 },
    rings: [{ age: t, size: 0.8 }, { age: t - TUGS / 2, size: 0.8 }, { age, size: 1.5 }].filter((r) => r.age >= 0 && r.age < RIPPLE_LIFE),
  };
}
