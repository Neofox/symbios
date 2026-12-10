/**
 * How each liquid is drawn, by material slug (plan 5, L3 and I33). The table holds water only. A
 * world whose rules hold a fluid without an entry is refused by `validateBlockAssets`, as an asset
 * refusal that never reloads.
 */

/**
 * A liquid's falls (plan 5, V3): one emitter of cube particles per fall, rated by its head, the
 * source body's level above the bottom of the `at` cell's layer. Cubes per lip and their outward
 * speed scale linearly with the head from `referenceHeadMm`, each within its range. The values
 * are defaults for the look gate.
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
 * Water's falls: 1/8-block cubes in water's colour mixed 40 % toward white; 16 cubes per lip at
 * 0.5 m/s at the 375 mm spill head (a pool at rest), within 4 to 32 cubes and 0.2 to 1.0 m/s, for
 * a head clamped to 125 to 2000 mm.
 */
export const FALL_DEFAULTS: FallLook = Object.freeze({
  cube: 0.0625,
  color: towardWhite(WATER_COLOR, 0.4),
  headMm: Object.freeze([125, 2000] as const),
  referenceHeadMm: 375,
  perLip: 16,
  perLipRange: Object.freeze([4, 32] as const),
  speed: 0.5,
  speedRange: Object.freeze([0.2, 1.0] as const),
  gravity: 9.8,
});

export const LIQUID_LOOKS: Readonly<Record<string, LiquidLook>> = Object.freeze({
  water: Object.freeze({ color: WATER_COLOR, opacity: 192 / 255, fall: FALL_DEFAULTS }),
});

/** The look of the liquid `slug`. Throws, naming the slug, when the table has none. */
export function liquidLook(slug: string): LiquidLook {
  const look = Object.hasOwn(LIQUID_LOOKS, slug) ? LIQUID_LOOKS[slug] : undefined;
  if (look === undefined) throw new Error(`no look for liquid "${slug}"`);
  return look;
}

/**
 * A falls preset for the look gate (`?falls=` on the dev page): `default` is each liquid's own
 * falls look; `dense` doubles its cube and its cubes per lip, the lip count and its range capped at
 * the range's top, so a fall reads as more water. The shipped look stays the default.
 */
export type FallPreset = "default" | "dense";

const DENSE = new WeakMap<FallLook, FallLook>();

/** `f` made dense: one object per look, so emitters compare equal between publications. */
function dense(f: FallLook): FallLook {
  let d = DENSE.get(f);
  if (d === undefined) {
    const top = f.perLipRange[1];
    d = Object.freeze({
      ...f,
      cube: f.cube * 2,
      perLip: Math.min(f.perLip * 2, top),
      perLipRange: Object.freeze([Math.min(f.perLipRange[0] * 2, top), top] as const),
    });
    DENSE.set(f, d);
  }
  return d;
}

/** The falls look of the liquid `slug` under `preset`. Throws, naming the slug, when it has no look. */
export function fallLook(slug: string, preset: FallPreset = "default"): FallLook {
  const f = liquidLook(slug).fall;
  return preset === "dense" ? dense(f) : f;
}
