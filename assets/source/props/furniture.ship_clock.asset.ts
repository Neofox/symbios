// A brass clock from a ship, on a stand of dark wood, with a small bell on top. It is ten past ten.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.ship_clock",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -3], [3, 14, 2]);
    const brass = c("brass.worn"), bright = c("gold.light"), hand = c("eye.dark");
    v.box(-4, 0, -3, 3, 0, 2, c("hull.dark")).box(-3, 1, -2, 2, 1, 1, c("hull.mid"));
    for (const x of [-4, 3]) v.box(x, 1, -1, x, 4, 0, c("hull.mid"));
    // The case lies on the two horns of the stand, its glass to the front.
    const round = (z: number, r: number, paint: number) => {
      for (let y = 2; y < 12; y++) for (let x = -4; x < 4; x++) if (Math.hypot(x + 0.5, y - 6.5) <= r) v.set(x, y, z, paint);
    };
    for (const z of [-2, -1, 0]) round(z, 4.3, brass);
    round(1, 4.3, bright);
    round(1, 3.2, c("cloth.cream"));
    for (const [x, y] of [[-1, 9], [0, 9], [-1, 4], [0, 4], [-3, 6], [-3, 7], [2, 6], [2, 7]] as const) v.set(x, y, 1, c("ruin.mid"));
    v.box(-1, 7, 2, 0, 7, 2, hand).set(-2, 8, 2, hand).set(1, 8, 2, hand);
    v.box(-1, 11, -1, 0, 11, 0, brass).box(-2, 12, -2, 1, 12, 1, bright).box(-1, 13, -1, 0, 13, 0, bright).box(-1, 14, -1, 0, 14, 0, brass);
    return { parts: [v.part("clock")] };
  },
} satisfies AssetSource;
