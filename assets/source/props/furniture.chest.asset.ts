// A chest for what it wants to keep: warm boards between brass bands, a rounded lid with a clasp.
// The part `lid` hangs on the back edge. The renderer lifts it while somebody is at the chest, and shows
// `contents` in it if it holds something (render/lid.ts).
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.chest",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-7, 0, -4], [6, 6, 2]);
    const board = (x: number, y: number) => c(x === -7 || x === 6 ? "hull.dark" : x === -4 || x === 3 ? "brass.worn" : y % 3 === 0 ? "hull.mid" : "hull.light");
    v.box(-7, 0, -4, 6, 6, 2, board).box(-6, 0, -4, 5, 0, 2, c("hull.dark"));
    // Hollow. In it lie a folded cloth, a ball of rope and something that shines.
    v.box(-6, 2, -3, 5, 6, 1, 0).box(-6, 1, -3, 5, 1, 1, c("hood.lining"));
    const contents = new Vol(ctx, [-6, 2, -3], [5, 4, 1]);
    contents.box(-6, 2, -3, -2, 3, 0, c("cloth.blue")).box(-6, 4, -3, -3, 4, 0, c("cloth.blue_light"));
    contents.box(0, 2, -2, 2, 3, 0, c("rope.mid")).box(4, 2, -1, 5, 2, 0, c("ore.gold")).box(3, 2, -3, 4, 3, -3, c("clay.light"));

    const lid = new Vol(ctx, [-7, -2, 0], [6, 3, 7]);
    lid.box(-7, 0, 0, 6, 1, 6, board).box(-7, 2, 0, 6, 2, 6, board).box(-7, 3, 1, 6, 3, 5, board);
    lid.box(-6, 0, 1, 5, 0, 5, c("hull.mid"));
    lid.box(-1, -1, 7, 0, 1, 7, c("brass.worn")).set(0, -2, 7, c("iron.mid"));
    lid.set(-1, -2, 7, c("iron.mid"));
    return { parts: [v.part("chest"), contents.part("contents"), lid.part("lid", { at: [0, 7, -4] })] };
  },
} satisfies AssetSource;
