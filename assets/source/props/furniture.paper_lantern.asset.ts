// A lantern of red paper on a bent pole. It hangs in a part `swing_1`, which the viewer lets sway a little in the
// wind; the light itself stays where it is. What it does for plants is the workshop rule's.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.paper_lantern",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 31, 3]);
    v.box(-4, 0, -3, 0, 1, 1, c("rock.mid")).box(-3, 0, -4, -1, 1, 2, c("rock.mid")).box(-3, 2, -2, -1, 2, 0, c("rock.light"));
    const pole = (_x: number, y: number) => c(y % 6 === 2 ? "bark.mid" : "plank.light");
    // Leave two voxels clear beside the pole for the shade to swing.
    v.box(-4, 3, -1, -3, 24, 0, pole).box(-3, 25, -1, -3, 27, 0, pole).box(-3, 28, -1, -1, 29, 0, pole);
    v.box(-1, 30, -1, 2, 30, 0, c("plank.light")).box(1, 29, -1, 2, 29, 0, c("plank.light"));
    v.box(-4, 24, -1, -3, 25, 0, c("rope.mid"));

    const paper = new Vol(ctx, [-2, -16, -3], [1, -1, 2]);
    paper.box(-1, -2, -1, 0, -1, 0, c("rope.mid"));
    paper.box(-2, -3, -2, 1, -3, 1, c("iron.mid"));
    // Rings of bamboo keep the paper round, and it is brightest where the candle stands.
    const width = [2.3, 2.7, 3, 3, 3, 3, 2.7, 2.3];
    paper.cyl(0, 0, (y) => width[y + 11]!, -11, -4, (_, y) => c(y % 3 === 0 ? "giant.cap_dark" : y === -7 || y === -8 ? "flame.deep" : "ember"));
    paper.box(-2, -12, -2, 1, -12, 1, c("iron.mid")).box(-1, -13, -1, 0, -13, 0, c("gold.light")).box(-1, -16, -1, 0, -14, 0, c("hive.mid"));
    return {
      parts: [
        v.part("pole"),
        paper.part("swing_1", { at: [2, 29, 0] }),
        { name: "flame", at: [2, 21, 0], hints: { light: { color: "#ff9a62", intensity: 6, distance: 9.5 } } },
      ],
    };
  },
} satisfies AssetSource;
