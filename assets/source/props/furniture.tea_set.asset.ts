// A pot and two cups of white china with a blue band, on a tray. The tea is poured.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.tea_set",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 8, 3]);
    const china = c("mushroom.spot"), blue = c("cloth.blue"), tea = c("roof.light");
    v.box(-4, 0, -4, 3, 0, 3, c("hull.mid")).box(-4, 0, 3, 3, 0, 3, c("brass.worn")).box(-4, 0, -4, 3, 0, -4, c("brass.worn"));
    // The pot, behind: round, with a band, a lid with a golden knob, its spout to one side and its handle to the other.
    v.box(-2, 1, -3, 1, 4, -1, china).box(-1, 1, -4, 0, 4, 0, china).box(-2, 2, -3, 1, 2, -1, blue).box(-1, 2, -4, 0, 2, 0, blue);
    v.box(-1, 5, -3, 0, 5, -1, china).box(-1, 6, -2, 0, 6, -2, c("gold.light"));
    v.box(2, 3, -2, 2, 3, -2, china).box(3, 4, -2, 3, 5, -2, china).box(-3, 4, -2, -3, 4, -2, blue).box(-4, 2, -2, -4, 4, -2, blue).box(-3, 2, -2, -3, 2, -2, blue);
    // The cups, with tea in them.
    for (const x of [-3, 2]) {
      for (const y of [1, 2]) v.box(x - 1, y, 1, x + 1, y, 1, china).box(x - 1, y, 0, x + 1, y, 2, china);
      v.set(x, 2, 1, tea).box(x - 1, 1, 2, x + 1, 1, 2, blue);
    }
    return { parts: [v.part("tea_set")] };
  },
} satisfies AssetSource;
