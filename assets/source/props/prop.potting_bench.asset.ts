// A potting bench with trestle feet, a deep seed tray and a folded indigo cloth.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "prop.potting_bench",
  version: 2,
  category: "prop",
  footprint: { width: 4, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-13, 0, -6], [12, 14, 5]);
    for (const x of [-10, 6]) {
      v.box(x, 0, -5, x + 3, 1, 4, c("beam.dark"));
      v.box(x, 2, -3, x + 3, 8, 2, c("beam.mid"));
    }
    v.box(-10, 3, -1, 9, 4, 0, c("beam.dark"));
    v.box(-13, 8, -6, 12, 9, 5, c("plank.dark"));
    v.box(-13, 10, -6, 12, 10, 5, c("plank.light"));
    v.box(-10, 11, -4, 1, 13, 3, c("beam.dark"));
    v.box(-9, 13, -3, 0, 13, 2, c("soil.tilled"));
    v.box(-7, 14, -1, -6, 14, 0, c("sprout.mid"));
    v.box(5, 11, -2, 9, 11, 5, c("cloth.blue"));
    v.box(5, 9, 5, 9, 10, 5, c("cloth.blue"));
    return {
      parts: [v.part("bench")],
      attachments: [
        { name: "ground_contact_l", at: [-8, 0, 0], yaw: 0 },
        { name: "ground_contact_r", at: [8, 0, 0], yaw: 0 },
      ],
    };
  },
} satisfies AssetSource;
