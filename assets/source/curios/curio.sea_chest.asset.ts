// A sailor's chest with a round lid, bound in iron. One end of it sticks out of the earth, the other is still
// deep in it.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { heap } from "../lib/buried.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.sea_chest",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 9, 3]);
    heap(ctx, v, [["dirt.mid", 3], ["sand.wet", 3], ["dirt.dark", 2]], 72, () => {
      for (let x = -4; x <= 3; x++) {
        const up = (x + 4) >> 1, band = x === -3 || x === 0 || x === 3;
        const wood = (row: number) => c(band ? (row > 4 ? "iron.light" : "iron.mid") : row === 3 ? "beam.dark" : row > 3 ? "roof.light" : "roof.mid");
        for (let row = 0; row <= 6; row++) {
          // The lid is narrower toward the top.
          const [z0, z1] = row === 6 ? [-2, 0] : row === 5 ? [-3, 1] : [-3, 2];
          if (up + row > 0) v.box(x, up + row, z0, x, up + row, z1, wood(row));
        }
      }
      // The lock, and a rope for a handle.
      v.box(0, 5, 3, 1, 6, 3, c("brass.worn")).set(1, 5, 3, c("eye.dark"));
    });
    return { parts: [v.part("chest")] };
  },
} satisfies AssetSource;
