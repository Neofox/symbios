// Upright loom with striped warp, two rollers and a hand shuttle.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "station.loom",
  version: 1,
  category: "furniture",
  footprint: { width: 3, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-12, 0, -4], [11, 23, 3]);
    for (const x of [-10, 7]) {
      v.box(x - 1, 0, -4, x + 3, 1, 3, c("hull.dark"));
      v.box(x, 2, -2, x + 2, 22, 0, c("hull.light"));
      v.box(x, 20, 1, x + 2, 21, 1, c("brass.worn"));
    }
    for (const y of [4, 20]) {
      v.box(-12, y, -2, 11, y + 1, 0, c("beam.dark"));
      v.box(-7, y, -2, 6, y + 1, 1, c("straw.mid"));
      for (const x of [-11, 10]) v.box(x, y - 1, -3, x, y + 2, 1, c("plank.mid"));
    }
    for (let x = -6; x <= 5; x++) v.box(x, 6, 0, x, 19, 0, c(x % 2 ? "cloth.cream" : "rope.mid"));
    v.box(-7, 6, 1, 6, 12, 1, c("cloth.blue"));
    for (const y of [7, 11]) v.box(-7, y, 1, 6, y, 1, c("cloth.blue_light"));
    for (let x = -6; x <= 5; x++) v.set(x, 8 + (x % 3 === 0 ? 1 : 0), 1, c("cloth.cream"));
    v.box(-9, 14, 1, 8, 15, 2, c("plank.dark"));
    const idle = new Vol(ctx, [-6, 12, 2], [0, 13, 3]);
    idle.box(-6, 12, 2, 0, 12, 2, c("hull.mid")).box(-4, 12, 3, -2, 13, 3, c("brass.worn"));
    const working = new Vol(ctx, [0, 12, 2], [6, 13, 3]);
    working.box(0, 12, 2, 6, 12, 2, c("hull.mid")).box(2, 12, 3, 4, 13, 3, c("cloth.cream"));
    const ready = new Vol(ctx, [-6, 3, 2], [5, 6, 3]);
    ready.box(-6, 3, 2, 5, 6, 3, c("cloth.blue")).box(-1, 3, 3, 0, 6, 3, c("cloth.cream"));
    return {
      parts: [
        v.part("loom"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", { hints: { variant: { station: "working" } } }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
