// A pine cone with its scales open.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.pine_cone",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 5, 3]);
    // A ring of scales with light tips over each ring of shade.
    const round = [1.5, 2.9, 2.3, 2.9, 1.6, 1.5];
    v.cyl(0, 0, (y) => round[y]!, 0, 5, (x, y, z) => {
      if (y % 2 === 0) return c("hull.dark");
      const edge = Math.hypot(x + 0.5, z + 0.5) > (y === 5 ? 0 : 2);
      return c(edge && (x + z + (y >> 1)) % 2 === 0 ? "clay.light" : "hull.light");
    });
    return { parts: [v.part("cone")] };
  },
} satisfies AssetSource;
