// Pieces of glass that the sea has rubbed round and dull.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.sea_glass",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 2, 3]);
    v.box(-3, 0, -1, -1, 0, 1, c("glass.sea")).box(-3, 1, 0, -2, 1, 1, c("glass.sea")).set(-3, 0, -1, 0);
    v.box(1, 0, -2, 2, 0, -1, c("glass.day")).set(1, 1, -2, c("glass.day"));
    v.box(1, 0, 1, 2, 0, 1, c("glade.lichen")).set(0, 0, 3, c("cloth.cream"));
    return { parts: [v.part("sea_glass")] };
  },
} satisfies AssetSource;
