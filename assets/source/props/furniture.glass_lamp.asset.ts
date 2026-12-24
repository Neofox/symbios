// A lamp of sea glass: a candle behind green and blue pieces that the sea has rubbed smooth, on feet of
// driftwood. It gives a little less light than the lantern. What it does for plants is the workshop rule's.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.glass_lamp",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 13, 3]);
    for (const x of [-3, 2]) for (const z of [-3, 2]) v.set(x, 0, z, c("driftwood.dark"));
    v.cyl(0, 0, 3.1, 1, 1, c("driftwood.mid"));
    const round = [2.9, 3.6, 3.6, 3.6, 3.6, 2.9];
    const glass = ["glass.sea_glow", "glass.sky_glow", "glass.glow"].map(c);
    v.cyl(0, 0, (y) => round[y - 2]!, 2, 7, (x, y, z) => {
      // Two rings of glass, green and blue by turns around the lamp, and the flame seen between them.
      if (y === 4 || y === 5) return glass[2]!;
      return glass[(Math.floor((x + 4) / 2) + Math.floor((z + 4) / 2) + (y > 5 ? 1 : 0)) % 2]!;
    });
    v.cyl(0, 0, 2.3, 8, 8, c("driftwood.light")).cyl(0, 0, 1.5, 9, 9, c("driftwood.mid"));
    v.box(-2, 10, 0, -2, 11, 0, c("rope.mid")).box(1, 10, 0, 1, 11, 0, c("rope.mid")).box(-1, 12, 0, 0, 12, 0, c("rope.mid"));
    return {
      parts: [
        v.part("lamp"),
        { name: "flame", at: [0, 5, 0], hints: { light: { color: "#ffc07a", intensity: 6, distance: 9.5 } } },
      ],
    };
  },
} satisfies AssetSource;
