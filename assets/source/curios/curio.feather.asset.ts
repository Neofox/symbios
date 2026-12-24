// A feather that stuck in the grass where it came down.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.feather",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 9, 3]);
    // Row by row from the quill up: where the shaft is, how wide the vane is on both sides of it, and its colour.
    for (const [y, x, left, right, name] of [[0, -3, 0, 0, "trim.cream"], [1, -2, 0, 0, "trim.cream"], [2, -2, 1, 1, "cloth.cream"], [3, -1, 1, 2, "cloth.cream"], [4, -1, 1, 2, "cloth.cream"], [5, 0, 2, 2, "cloth.blue_light"], [6, 0, 1, 2, "cloth.blue_light"], [7, 1, 1, 2, "cloth.blue"], [8, 1, 0, 2, "study_stone_7"], [9, 2, 0, 1, "study_stone_7"]] as const) {
      v.box(x - left, y, 0, x + right, y, 0, c(name));
      if (y < 8) v.set(x, y, 0, c("trim.cream"));
    }
    return { parts: [v.part("feather")] };
  },
} satisfies AssetSource;
