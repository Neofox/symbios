// A fishing rod as long as the creature is tall: a bent twig with a wrapped grip. Its line starts at `tip`.
// The butt is the bottom-centre pivot. Held out, the twig bends down toward the water.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.tool.rod",
  version: 1,
  category: "item",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 29, 3]);
    v.box(-1, 0, -1, 0, 8, 0, c("bark.mid")).box(-1, 1, -1, 0, 4, 0, c("boot.leather"));
    // The rope that holds the line to the wood.
    v.box(-1, 5, -1, 0, 5, 0, c("rope.mid"));
    // Above the grip it is as thin as a twig is, and bends more and more.
    v.box(-1, 9, -1, -1, 15, 0, c("bark.light")).box(-1, 16, 0, -1, 21, 0, c("bark.light"));
    v.box(-1, 21, 1, -1, 25, 1, c("bark.light")).box(-1, 25, 2, -1, 28, 2, c("bark.mid"));
    // Where side twigs were cut off, and one last leaf.
    v.set(0, 12, 0, c("bark.mid"));
    v.set(-2, 18, 0, c("bark.mid"));
    v.set(0, 21, 0, c("sprout.mid"));
    v.set(1, 22, 0, c("sprout.light"));
    v.set(-1, 28, 2, c("rope.mid"));
    return {
      parts: [v.part("rod")],
      attachments: [{ name: "grip", at: [0, 3, 0], yaw: 0 }, { name: "tip", at: [-0.5, 28.5, 2.5], yaw: 0 }],
    };
  },
} satisfies AssetSource;
