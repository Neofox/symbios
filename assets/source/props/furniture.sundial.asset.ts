// A stone table with twelve marks on it and a twig that points at the pole of the sky. The island's sun
// throws its shadow, so it tells the hour.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.sundial",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 20, 7]);
    v.box(-6, 0, -6, 5, 0, 5, c("ruin.dark")).box(-5, 1, -5, 4, 2, 4, c("ruin.mid"));
    v.box(-3, 3, -3, 2, 9, 2, c("ruin.light")).box(-3, 5, -3, 2, 5, 2, c("ruin.mid")).box(-4, 9, -4, 3, 9, 3, c("ruin.mid"));
    v.cyl(0, 0, 6.6, 10, 10, c("ruin.mid")).cyl(0, 0, 7.4, 11, 11, c("ruin.light"));
    for (let h = 0; h < 12; h++) {
      const a = (h * Math.PI) / 6, far = h % 3 ? 6 : 5.6, x = Math.floor(Math.sin(a) * far), z = Math.floor(Math.cos(a) * far);
      v.set(x, 11, z, c(h % 3 ? "ruin.dark" : "scarf.rust"));
    }
    v.cyl(0, 0, 1.5, 12, 12, c("brass.worn"));
    // The pointer leans to the back, held by a small stay.
    v.line([0, 12, 1], [0, 20, -4], 0.8, c("bark.dark")).box(-1, 12, -4, -1, 16, -4, c("brass.worn"));
    return { parts: [v.part("sundial")] };
  },
} satisfies AssetSource;
