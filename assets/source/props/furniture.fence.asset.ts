// A length of fence, one metre long and one high: two rough rails on three posts. The outer posts are half as
// wide as the middle one, so that two lengths side by side make one row with a post every half metre.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.fence",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 15, 3]);
    const bark = pick(ctx, [["bark.light", 4], ["beam.mid", 3], ["bark.mid", 1]], 74, 3), rail = pick(ctx, [["plank.mid", 4], ["plank.light", 2], ["plank.dark", 1]], 75, 4);
    for (const [x0, x1, top] of [[-8, -8, 14], [-1, 0, 15], [7, 7, 14]] as const) {
      v.box(x0, 0, -1, x1, top, 0, (x, y, z) => (y === top ? c("wood.sap") : y < 2 ? c("bark.dark") : bark(x, y, z)));
    }
    // Split from young trees and never planed: they are thicker here and thinner there, and alike at both ends.
    for (const y of [4, 10]) {
      v.box(-8, y, 1, 7, y + 1, 1, rail);
      v.box(-6, y + 2, 1, y === 4 ? 1 : -3, y + 2, 1, rail).box(y === 4 ? 3 : -1, y - 1, 1, 5, y - 1, 1, c("plank.dark"));
      for (const x of [-8, 0, 7]) v.set(x, y + 1, 1, c("iron.mid"));
    }
    v.box(-2, 0, -1, -2, 1, 0, c("ruin.moss")).box(-7, 0, -1, -7, 0, 0, c("ruin.moss")).set(1, 0, 0, c("ruin.moss"));
    return { parts: [v.part("fence")] };
  },
} satisfies AssetSource;
