// A kite that stands in the wind, on a string from a peg in the ground. The string with the kite is a part
// `swing_1` that turns about the peg, and its tail a part `swing_2`: the viewer lets both go to and fro in the
// island's wind (render/wind.ts).
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.kite",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const peg = new Vol(ctx, [-4, 0, -4], [3, 4, 3]);
    peg.box(-1, 0, 2, 0, 4, 3, c("beam.mid")).box(-1, 2, 2, 0, 3, 3, c("rope.mid")).box(-2, 2, 2, 1, 2, 3, c("rope.mid"));
    peg.box(-2, 0, 1, 1, 0, 3, c("beam.dark"));

    // From the peg up and away from it, with a belly.
    const air = new Vol(ctx, [-4, 0, -7], [3, 45, 1]);
    const back = [0, 0, -1, -1, -2, -2, -2, -2, -2, -3, -3];
    for (let y = 2; y < 36; y++) air.set(0, y, back[Math.floor(y / 3.2)]!, c("rope.mid"));
    // The sail: four fields around the cross of its spars, widest above the middle.
    const wide = [1, 1, 1, 2, 2, 3, 3, 4, 4, 4, 4, 3, 3, 2, 1], low = 30;
    wide.forEach((half, row) => {
      const y = low + row, up = row >= 8;
      air.box(-half, y, -5, -1, y, -5, c(up ? "hive.mid" : "cloth.blue")).box(0, y, -5, half - 1, y, -5, c(up ? "giant.cap" : "cloth.cream"));
    });
    air.box(0, low, -6, 0, low + 14, -6, c("plank.light")).box(-4, low + 8, -6, 3, low + 8, -6, c("plank.light"));
    air.set(0, 36, -4, c("rope.mid"));

    // Bows of cloth on a string.
    const tail = new Vol(ctx, [-2, -14, 0], [2, 0, 0]);
    const drift = [0, 0, 0, 1, 1, 1, 0, 0, 0, -1, -1, -1, 0, 0, 0];
    drift.forEach((x, i) => tail.set(x, -i, 0, c("cloth.cream")));
    for (const [down, name] of [[3, "giant.cap"], [7, "hive.mid"], [11, "cloth.blue"]] as const) {
      const x = drift[down]!;
      tail.box(x - 1, -down, 0, x + 1, -down, 0, c(name)).set(x - 1, -down - 1, 0, c(name)).set(x + 1, -down + 1, 0, c(name));
    }
    return {
      parts: [
        peg.part("peg"),
        air.part("swing_1", { at: [0.5, 3, 2.5], children: [tail.part("swing_2", { at: [0, low - 1, -4.5] }, [0.5, 0, 0.5])] }, [0.5, 0, 0.5]),
      ],
    };
  },
} satisfies AssetSource;
