/**
 * How each liquid is drawn, by material slug (plan 5, L3 and I33). The table holds water only. A
 * world whose rules hold a fluid without an entry is refused by `validateBlockAssets`, as an asset
 * refusal that never reloads.
 */

/**
 * A liquid's falls (plan 5, V3): one emitter of cube particles per fall, rated by its head, the
 * source body's level above the bottom of the `at` cell's layer. Cubes per lip and their outward
 * speed scale linearly with the head from `referenceHeadMm`, each within its range.
 */
export interface FallLook {
  /** Cube edge, metres. */
  readonly cube: number;
  /** sRGB, 0 to 255 per channel. */
  readonly color: readonly [number, number, number];
  /** The head's range, mm: a head outside it is clamped. */
  readonly headMm: readonly [number, number];
  /** The head, mm, at which a lip emits `perLip` cubes at `speed`. */
  readonly referenceHeadMm: number;
  /** Cubes per lip at the reference head, and their range. */
  readonly perLip: number;
  readonly perLipRange: readonly [number, number];
  /** Speed outward from the lip face at the reference head, m/s, and its range. */
  readonly speed: number;
  readonly speedRange: readonly [number, number];
  /** Downward acceleration, m/s². */
  readonly gravity: number;
}

/** A liquid's flat surface (sRGB colour, 0 to 255 per channel, and opacity in [0, 1]) and its falls. */
export interface LiquidLook {
  readonly color: readonly [number, number, number];
  readonly opacity: number;
  readonly fall: FallLook;
}

/** Water is the voxel look's rgba(28, 191, 255, 192). */
const WATER_COLOR = Object.freeze([28, 191, 255] as const);

/** `c` mixed `t` of the way toward white. */
const towardWhite = (c: readonly [number, number, number], t: number): readonly [number, number, number] =>
  Object.freeze([c[0] + (255 - c[0]) * t, c[1] + (255 - c[1]) * t, c[2] + (255 - c[2]) * t] as const);

/**
 * Water's falls: quarter-block cubes in water's colour mixed 40 % toward white; 32 cubes per lip
 * at 0.5 m/s at the 375 mm spill head (a pool at rest), within 8 to 32 cubes and 0.2 to 1.0 m/s,
 * for a head clamped to 125 to 2000 mm. The dense look chosen at the plan 5 look gate.
 */
export const FALL_DEFAULTS: FallLook = Object.freeze({
  cube: 0.125,
  color: towardWhite(WATER_COLOR, 0.4),
  headMm: Object.freeze([125, 2000] as const),
  referenceHeadMm: 375,
  perLip: 32,
  perLipRange: Object.freeze([8, 32] as const),
  speed: 0.5,
  speedRange: Object.freeze([0.2, 1.0] as const),
  gravity: 9.8,
});

export const LIQUID_LOOKS: Readonly<Record<string, LiquidLook>> = Object.freeze({
  water: Object.freeze({ color: WATER_COLOR, opacity: 192 / 255, fall: FALL_DEFAULTS }),
});

/**
 * A frozen body (W2.1): pale blue-white and nearly opaque, so the bed no longer shows through. The
 * table holds liquids, not states: ice is the frozen look of any liquid in it. Its `fall` is water's,
 * kept only so the type is whole; falls.ts draws a body's falls from its own liquid's look.
 */
export const ICE_LOOK: LiquidLook = Object.freeze({
  color: Object.freeze([214, 236, 250] as const),
  opacity: 0.94,
  fall: FALL_DEFAULTS,
});

/**
 * Ice under snow (W2.1): the ice look moved half way to white under a dusting (level 1) and all
 * the way under deep snow (level 2), as the block mesher whitens a snowy top.
 */
const whitened = (t: number): LiquidLook => Object.freeze({
  ...ICE_LOOK,
  color: Object.freeze(ICE_LOOK.color.map((c) => Math.round(c + (255 - c) * t)) as unknown as readonly [number, number, number]),
});
const SNOWY_ICE_LOOKS: readonly LiquidLook[] = [ICE_LOOK, whitened(0.5), whitened(1)];

/**
 * The look of the liquid `slug`, or its ice look when `frozen`, whitened by the snow `level` (0, 1
 * or 2) that lies on it. Throws, naming the slug, when the table has none, frozen or not.
 */
export function liquidLook(slug: string, frozen = false, snow: 0 | 1 | 2 = 0): LiquidLook {
  const look = Object.hasOwn(LIQUID_LOOKS, slug) ? LIQUID_LOOKS[slug] : undefined;
  if (look === undefined) throw new Error(`no look for liquid "${slug}"`);
  return frozen ? SNOWY_ICE_LOOKS[snow]! : look;
}

/** The falls look of the liquid `slug`. Throws, naming the slug, when it has no look. */
export function fallLook(slug: string): FallLook {
  return liquidLook(slug).fall;
}
