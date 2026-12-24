// A pebble, round and smooth, with a white band around it.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.pebble",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 2, 3]);
    const stone = (x: number, y: number) => c(x === 0 ? "cloth.cream" : y === 0 ? "fieldstone.face" : y === 1 ? "fieldstone.edge" : "chimney.smoke");
    v.box(-3, 0, -2, 2, 1, 1, stone).box(-2, 0, -3, 1, 1, 2, stone).box(-2, 2, -2, 1, 2, 1, stone);
    for (const x of [-3, 2]) for (const z of [-2, 1]) v.set(x, 1, z, 0);
    return { parts: [v.part("pebble")] };
  },
} satisfies AssetSource;
