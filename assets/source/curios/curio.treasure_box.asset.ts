// A small box of planks with brass corners, tipped over in the earth that somebody once threw on it. A coin
// has come out.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { heap } from "../lib/buried.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.treasure_box",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 8, 3]);
    heap(ctx, v, [["dirt.mid", 4], ["dirt.deep", 3], ["soil.tilled", 2]], 71, () => {
      // It leans: each pair of rows across stands one higher than the one before.
      for (let x = -3; x <= 2; x++) {
        const up = 1 + ((x + 3) >> 1);
        const edge = x === -3 || x === 2;
        v.box(x, up, -3, x, up + 4, 1, (_, y, z) => {
          if (edge && (y === up + 4 || z === 1 || z === -3)) return c("brass.worn");
          // The lid is lighter, with a dark line under it.
          return c(y === up + 4 ? "hull.light" : y === up + 3 ? "hull.dark" : "hull.mid");
        });
      }
      v.box(-1, 4, 2, 0, 5, 2, c("gold.light")).set(-1, 4, 2, c("iron.mid"));
      v.box(2, 1, 2, 3, 1, 2, c("gold.light"));
    });
    return { parts: [v.part("box")] };
  },
} satisfies AssetSource;
