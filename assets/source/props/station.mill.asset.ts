// A hand quern on a raised timber bed. The grain feeds through the centre of the runner.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "station.mill",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 18, 7]);
    for (const x of [-7, 4]) for (const z of [-6, 3]) {
      v.box(x, 0, z, x + 2, 4, z + 2, c("hull.mid"));
      v.box(x, 1, z, x + 2, 1, z + 2, c("beam.dark"));
    }
    v.box(-8, 5, -8, 7, 6, 6, c("plank.mid"));
    v.box(-4, 1, 3, 3, 2, 7, c("hull.dark")).box(-3, 2, 4, 2, 2, 6, c("beam.mid"));
    v.box(-2, 3, 5, 1, 7, 6, c("plank.dark"));
    v.cyl(0, -1, 7, 7, 9, c("fieldstone.shadow")).cyl(0, -1, 7, 10, 12, c("fieldstone.face"));
    v.cyl(0, -1, 6.6, 13, 13, (x, _y, z) => c(x === z || x === -z - 2 ? "rock.mid" : "fieldstone.edge"));
    v.cyl(0, -1, 2.4, 13, 13, c("rock.deep"));
    v.box(3, 13, -3, 5, 14, -1, c("iron.mid"));
    v.box(4, 15, -2, 4, 17, -2, c("hull.mid")).box(3, 17, -3, 5, 18, -1, c("plank.light"));
    const idle = new Vol(ctx, [-2, 13, -3], [1, 14, 0]);
    idle.cyl(0, -1, 1.8, 14, 14, c("beam.mid"));
    const working = new Vol(ctx, [-3, 13, -4], [2, 16, 1]);
    working.cyl(0, -1, 2, 13, 14, c("straw.dark")).cyl(0, -1, 1.5, 15, 15, c("straw.mid"));
    const ready = new Vol(ctx, [-3, 3, 4], [2, 4, 7]);
    ready.box(-3, 3, 4, 2, 3, 6, c("trim.cream")).box(-2, 4, 5, 1, 4, 6, c("cloth.cream"));
    return {
      parts: [
        v.part("quern"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", { hints: { variant: { station: "working" } } }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
