// Low planting bench with a thick inset worktop and a seed drawer under the lip.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "prop.potting_bench",
  version: 3,
  category: "prop",
  footprint: { width: 4, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-11, 0, -8], [10, 13, 7]);
    // Heavy side cheeks carry the top. The open knee space is visible from the front.
    for (const x of [-10, 6]) {
      v.box(x, 0, -7, x + 3, 1, 6, c("beam.dark"));
      v.box(x, 2, -6, x + 3, 8, 5, c("plank.dark"));
      v.box(x, 2, 5, x + 3, 3, 6, c("plank.mid"));
    }
    v.box(-7, 2, -6, 6, 3, 3, c("plank.dark"));
    v.box(-7, 4, -6, 6, 6, -4, c("beam.dark"));
    v.box(-11, 7, -8, 10, 10, 7, c("plank.dark"));
    v.box(-10, 10, -7, 9, 10, 6, c("plank.mid"));
    v.box(-8, 10, -6, 7, 10, 5, c("plank.light"));
    v.box(-8, 6, 7, -1, 8, 7, c("plank.mid"));
    v.box(-5, 7, 7, -4, 7, 7, c("brass.worn"));
    // A little terracotta seed pot gives the bench its purpose at island scale.
    v.box(4, 11, -5, 7, 12, -2, c("clay.dark"));
    v.box(3, 13, -6, 8, 13, -1, c("clay.light"));
    v.box(4, 13, -5, 7, 13, -2, c("soil.tilled"));
    return {
      parts: [v.part("bench")],
      attachments: [
        { name: "ground_contact_l", at: [-8, 0, 0], yaw: 0 },
        { name: "ground_contact_r", at: [8, 0, 0], yaw: 0 },
      ],
    };
  },
} satisfies AssetSource;
