// A small house on a post, with a round door, a perch and a roof of straw.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.birdhouse",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 30, 3]);
    v.box(-1, 0, -1, 0, 17, 0, c("bark.mid")).box(-2, 0, -2, 1, 1, 1, c("rock.dark")).box(-2, 15, -1, 1, 16, 0, c("bark.dark"));
    v.box(-4, 18, -4, 3, 18, 3, c("plank.dark"));
    v.box(-3, 19, -3, 2, 25, 2, (x) => c((x + 3) % 3 === 2 ? "plank.mid" : "plank.light"));
    for (const x of [-3, 2]) for (const z of [-3, 2]) v.box(x, 19, z, x, 24, z, c("beam.mid"));
    v.box(-1, 22, 2, 0, 23, 2, c("cave.dark")).box(-1, 20, 3, 0, 20, 3, c("beam.dark"));
    // Straw in four courses, the ridge tied down with rope.
    for (const [k, name] of ["straw.dark", "straw.mid", "straw.dark", "straw.mid"].entries()) for (const x of [-4 + k, 3 - k]) v.box(x, 24 + k, -4, x, 25 + k, 3, c(name));
    v.box(-2, 25, -3, 1, 25, 2, c("plank.light")).box(-1, 26, -3, 0, 26, 2, c("plank.light"));
    v.box(-1, 28, -4, 0, 28, 3, c("rope.mid")).box(-1, 29, -4, 0, 29, -4, c("bark.dark")).box(-1, 29, 3, 0, 29, 3, c("bark.dark"));
    return { parts: [v.part("birdhouse")] };
  },
} satisfies AssetSource;
