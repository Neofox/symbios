// A bottle of green glass with a cork and a rolled letter in it, half sunk in the sand. One sees the letter
// through the part `tinted`.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.bottle",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 3, 3]);
    // The letter with its ribbon, the thick bottom, the shoulder, the neck and the cork.
    v.box(-3, 1, 0, 0, 1, 0, c("cloth.cream")).set(-1, 1, 0, c("scarf.rust"));
    v.box(-4, 0, -1, -4, 2, 1, c("glass.bottle")).box(-3, 0, -1, 0, 0, 1, c("glass.bottle"));
    v.box(1, 1, 0, 2, 1, 0, c("glass.bottle")).set(3, 1, 0, c("rope.mid"));
    v.box(1, 0, -1, 1, 0, 1, c("glass.bottle"));
    const glass = new Vol(ctx, [-4, 0, -4], [3, 3, 3]);
    glass.box(-3, 1, -1, 0, 2, 1, c("glass.sea")).box(-3, 1, 0, 0, 1, 0, 0);
    return { parts: [v.part("bottle"), glass.part("tinted")] };
  },
} satisfies AssetSource;
