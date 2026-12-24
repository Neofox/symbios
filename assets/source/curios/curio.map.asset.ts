// An old map, rolled up, with a blue ribbon around it. One edge has come loose, and there is a red cross on it.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.map",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 4, 3]);
    const paper = (x: number, y: number) => c(x === -4 || x === 3 ? "sand.dark" : y > 2 ? "cloth.cream" : "sand.light");
    v.box(-4, 0, -3, 3, 3, -1, paper).box(-4, 1, -4, 3, 2, 0, paper);
    // One looks into the roll at both ends.
    for (const x of [-4, 3]) v.box(x, 1, -3, x, 2, -1, c("sand.wet")).set(x, 2, -2, c("beam.dark"));
    // The loose edge, with the way to the cross on it. A corner is torn off.
    v.box(-4, 0, 0, 3, 0, 3, c("sand.light")).box(-4, 0, 3, -3, 0, 3, 0);
    v.set(-3, 0, 1, c("bark.mid")).set(-2, 0, 2, c("bark.mid")).set(-1, 0, 2, c("bark.mid"));
    v.set(1, 0, 1, c("giant.cap")).set(2, 0, 2, c("giant.cap")).set(1, 0, 3, c("giant.cap")).set(3, 0, 1, c("giant.cap")).set(3, 0, 3, c("giant.cap"));
    v.box(-1, 0, -3, 0, 3, -1, c("cloth.blue")).box(-1, 1, -4, 0, 2, 0, c("cloth.blue"));
    v.box(-2, 4, -2, 1, 4, -2, c("cloth.blue_light")).set(-2, 4, -3, c("cloth.blue")).set(1, 4, -1, c("cloth.blue"));
    return { parts: [v.part("map")] };
  },
} satisfies AssetSource;
