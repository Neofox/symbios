import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.honeycomb",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const v = new Vol(ctx, [-3, -3, -1], [2, 2, 0]);
    // A ragged slice of comb, with two rows of open cells and one hanging drop.
    for (let y = -2; y <= 2; y++) {
      const inset = Math.abs(y) === 2 ? 1 : 0;
      v.box(-3 + inset, y, -1, 2 - inset, y, 0, ctx.c(y === 2 ? "hive.band" : "hive.mid"));
    }
    for (const z of [-1, 0]) {
      for (const x of [-2, 0]) v.set(x, 1, z, ctx.c("hive.dark"));
      for (const x of [-1, 1]) v.set(x, -1, z, ctx.c("hive.dark"));
    }
    v.set(1, -3, 0, ctx.c("hive.band"));
    return { parts: [v.part("honeycomb")] };
  },
} satisfies AssetSource;
