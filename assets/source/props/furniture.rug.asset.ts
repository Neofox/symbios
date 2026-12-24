// A felt rug with fringes, to walk and to sit on. It blocks nothing, and lies one voxel high.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.rug",
  version: 1,
  category: "furniture",
  footprint: { width: 3, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-12, 0, -8], [11, 0, 7]);
    v.box(-11, 0, -8, 10, 0, 7, (x, _y, z) => {
      const across = Math.abs(x + 0.5), along = Math.abs(z + 0.5);
      if (across > 9.5 || along > 6.5) return c("scarf.rust");
      if (across > 8.5 || along > 5.5) return c("cloth.cream");
      // A row of three diamonds, each inside another.
      const d = Math.abs(((across + 3) % 6) - 3) + along;
      return c(d < 1.6 ? "cloth.cream" : d < 3.2 ? "cloth.blue" : d < 4.3 ? "scarf.sun" : "scarf.rust");
    });
    for (let z = -8; z <= 7; z += 2) for (const x of [-12, 11]) v.set(x, 0, z + (x < 0 ? 0 : 1), c("trim.cream"));
    return { parts: [v.part("rug")] };
  },
} satisfies AssetSource;
