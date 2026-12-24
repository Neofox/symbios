// A hand drum: a low barrel of dark wood with a pale skin laced to it. It hangs before the creature's belly while
// it plays (render/clips.ts). The foot is the bottom-centre pivot, and one beats it at `skin`.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.tool.drum",
  version: 1,
  category: "item",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 5, 3]);
    v.cyl(0, 0, (y) => (y === 0 ? 2.9 : y === 5 ? 3.1 : 3.6), 0, 5, (x, y, z) => {
      if (y > 3) return c(y === 4 ? "trim.cream" : "cloth.cream");
      if (y === 0) return c("roof.ridge");
      // Laced up and down over the wood.
      const around = Math.round((Math.atan2(z + 0.5, x + 0.5) / Math.PI) * 6);
      return c(around % 3 === (y > 2 ? 0 : 1) ? "rope.mid" : "roof.dark");
    });
    v.box(-1, 5, -1, 0, 5, 0, c("fur.belly"));
    return { parts: [v.part("drum")], attachments: [{ name: "grip", at: [0, 4, 0], yaw: 0 }, { name: "skin", at: [0, 6, 0], yaw: 0 }] };
  },
} satisfies AssetSource;
