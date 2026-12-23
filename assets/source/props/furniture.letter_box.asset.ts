// A letter box on a post. The viewer raises its flag while a visitor's letter waits in it.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.letter_box",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 21, 3]);
    v.box(-1, 0, -1, 0, 11, 0, c("beam.dark")).box(-2, 0, -2, 1, 0, 1, c("rock.dark"));
    v.box(-3, 12, -4, 2, 18, 3, c("cloth.blue")).box(-2, 19, -4, 1, 19, 3, c("cloth.blue_light"));
    v.box(-2, 16, 3, 1, 16, 3, c("beam.dark")).box(-1, 14, 3, 0, 14, 3, c("brass.worn"));
    const flag = new Vol(ctx, [3, 13, -2], [3, 21, 1]);
    flag.box(3, 14, -2, 3, 20, -2, c("beam.mid")).box(3, 18, -1, 3, 20, 1, c("carrot.orange"));
    return { parts: [v.part("box"), flag.part("flag")] };
  },
} satisfies AssetSource;
