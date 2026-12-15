// Trestle bench with a pegged top, low lumber rack and iron screw vise.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "station.workbench",
  version: 1,
  category: "furniture",
  footprint: { width: 3, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-12, 0, -8], [11, 16, 7]);
    for (const x of [-10, 7]) {
      v.box(x, 0, -7, x + 2, 1, 6, c("beam.dark"));
      for (const z of [-6, 3]) {
        v.box(x, 2, z, x + 2, 9, z + 2, c("hull.mid"));
        v.box(x - 1, 8, z, x + 3, 9, z + 2, c("beam.dark"));
      }
      v.box(x, 2, -4, x + 2, 3, 4, c("hull.dark"));
    }
    v.box(-8, 2, -3, 7, 3, 2, c("beam.dark"));
    v.box(-8, 4, -3, 6, 4, 0, c("plank.light")).box(-5, 5, -2, 7, 5, 0, c("plank.mid"));
    v.box(-12, 10, -8, 11, 11, 5, c("plank.dark"));
    for (let i = 0; i < 4; i++) {
      const z = i * 3 - 7;
      v.box(-12, 12, z, 11, 12, z + 2, c(i % 2 ? "plank.light" : "wood.sap"));
      for (const x of [-9, 8]) v.set(x, 12, z + 1, c("beam.mid"));
    }
    // Leather front jaw and winding handle, facing +Z.
    v.box(3, 8, 6, 9, 12, 6, c("hull.light")).box(5, 9, 7, 7, 11, 7, c("iron.mid"));
    v.box(6, 7, 7, 6, 13, 7, c("brass.worn"));
    v.box(-9, 13, -6, -4, 14, -4, c("hull.mid")).box(-7, 14, -6, -6, 16, -4, c("iron.light"));
    v.box(3, 13, -6, 9, 13, -5, c("brass.worn"));
    for (const x of [3, 6, 9]) v.set(x, 13, -5, c("iron.mid"));

    const idle = new Vol(ctx, [-8, 13, -2], [0, 14, 3]);
    idle.box(-8, 13, -2, -1, 13, 3, c("cloth.cream")).box(-8, 14, -2, -8, 14, 3, c("trim.cream"));
    idle.box(-6, 13, -1, -3, 13, -1, c("cloth.blue")).box(-6, 13, -1, -6, 13, 2, c("cloth.blue"));
    const working = new Vol(ctx, [-9, 13, -2], [8, 16, 3]);
    working.box(-9, 13, -2, 8, 14, 3, c("hull.light")).box(-2, 15, -1, 3, 16, 2, c("iron.mid"));
    const ready = new Vol(ctx, [-8, 13, -2], [6, 16, 3]);
    ready.box(-8, 13, -2, 6, 15, 3, c("plank.mid")).box(-2, 13, -2, -1, 16, 3, c("cloth.blue"));
    return {
      parts: [
        v.part("trestle"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", { hints: { variant: { station: "working" } } }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
