// A heap of dug-up earth, for what lies half buried in it.
import type { BuildContext } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, type Vol } from "./kit.ts";

/**
 * Fills one block with a flat heap, and grass that has begun to grow back over it. What lies in it comes in
 * between, and then more earth over the end at -X, which is still deep in the ground.
 */
export function heap(ctx: BuildContext, v: Vol, tones: [string, number][], seed: number, put: () => void): void {
  const earth = pick(ctx, tones, seed, 2), c = ctx.c;
  for (const [y, r] of [[0, 4.5], [1, 3.9], [2, 2.6]] as const) v.cyl(0, 0, r, y, y, earth);
  put();
  for (const [y, r] of [[2, 3.3], [3, 2.7], [4, 1.8]] as const) v.cyl(-3.6, -1, r, y, y, earth);
  // Crumbs at its edge.
  v.set(-4, 0, 3, 0).set(3, 0, -4, 0);
  for (const [x, y, z] of [[-4, 1, 0], [-3, 1, -3], [-2, 1, 3], [2, 1, 3]] as const) v.set(x, y, z, c(y + x > -2 ? "grass.mid" : "grass.dark"));
}
