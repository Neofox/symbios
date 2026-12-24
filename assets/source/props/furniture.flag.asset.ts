// A flag on a pole that stands in a heap of stones. The cloth is bare, to paint on. The renderer hangs one
// that moves in the wind in the place of the part `cloth`, with the picture on both sides (render/flag.ts).
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.flag",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 31, 3]);
    for (const [x, z, w, h, d, shade] of [[-8, -3, 3, 2, 3, "rock.dark"], [-6, 0, 3, 3, 3, "fieldstone.face"], [-8, 0, 2, 1, 3, "rock.mid"], [-5, -4, 3, 1, 4, "ruin.mid"]] as const) v.box(x, 0, z, x + w - 1, h - 1, z + d - 1, c(shade));
    v.box(-7, 0, -1, -7, 30, -1, (_x, y) => c(y % 9 === 4 ? "bark.dark" : "bark.light")).box(-7, 31, -1, -7, 31, -1, c("brass.worn"));
    v.set(-7, 29, -1, c("rope.mid"));
    v.set(-7, 17, -1, c("rope.mid"));
    const cloth = new Vol(ctx, [-6, 16, -1], [7, 29, -1]);
    cloth.box(-6, 16, -1, 7, 29, -1, (x) => c(x === 7 ? "trim.cream" : "cloth.cream"));
    return { parts: [v.part("pole"), cloth.part("cloth")] };
  },
} satisfies AssetSource;
