/**
 * How each liquid is drawn, by material slug (plan 5, L3 and I33). The table holds water only. A
 * world whose rules hold a fluid without an entry is refused by `validateBlockAssets`, as an asset
 * refusal that never reloads.
 */

/** A liquid's flat surface: sRGB colour, 0 to 255 per channel, and opacity in [0, 1]. */
export interface LiquidLook {
  readonly color: readonly [number, number, number];
  readonly opacity: number;
}

/** Water is the voxel look's rgba(28, 191, 255, 192). */
export const LIQUID_LOOKS: Readonly<Record<string, LiquidLook>> = Object.freeze({
  water: Object.freeze({ color: Object.freeze([28, 191, 255] as const), opacity: 192 / 255 }),
});

/** The look of the liquid `slug`. Throws, naming the slug, when the table has none. */
export function liquidLook(slug: string): LiquidLook {
  const look = Object.hasOwn(LIQUID_LOOKS, slug) ? LIQUID_LOOKS[slug] : undefined;
  if (look === undefined) throw new Error(`no look for liquid "${slug}"`);
  return look;
}
