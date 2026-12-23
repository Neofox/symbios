// A reed flute. The low end is the bottom-centre pivot.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.tool.flute",
  version: 1,
  category: "item",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 13, 3]);
    v.box(-1, 0, -1, 0, 12, 0, c("rope.mid")).box(-1, 3, -1, 0, 3, 0, c("boot.leather")).box(-1, 11, -1, 0, 11, 0, c("boot.leather"));
    for (const y of [5, 7, 9]) v.set(0, y, 0, c("beam.dark"));
    return { parts: [v.part("flute")], attachments: [{ name: "grip", at: [0, 3, 0], yaw: 0 }] };
  },
} satisfies AssetSource;
