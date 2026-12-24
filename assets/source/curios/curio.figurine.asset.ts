// A sailor as long as a hand, carved from a piece of wood and painted: a yellow hat, a white beard and
// a blue jacket. He stands with his feet apart, as on a ship.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.figurine",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -3], [3, 9, 2]);
    const wood = c("wood.sap"), jacket = c("cloth.blue"), hat = c("hive.mid");
    v.box(-4, 0, -3, 3, 0, 2, c("beam.mid")).box(-3, 0, 2, 2, 0, 2, c("plank.mid"));
    for (const x of [-2, 1]) v.set(x, 1, -1, c("study_stone_8")).set(x, 1, 0, c("study_stone_8")).set(x, 1, 1, c("hull.dark"));
    v.box(-2, 2, -1, 1, 4, 0, jacket).box(-1, 2, 1, 0, 3, 1, jacket).set(-1, 2, 1, c("gold.light")).set(-1, 3, 1, c("gold.light"));
    for (const x of [-3, 2]) v.box(x, 3, -1, x, 4, 0, jacket).box(x, 2, 0, x, 2, 0, wood);
    v.box(-2, 5, -1, 1, 7, 1, wood);
    // The beard goes down over the jacket.
    v.box(-2, 5, 1, 1, 5, 1, c("cloth.cream")).box(-1, 4, 1, 0, 4, 1, c("cloth.cream"));
    v.set(-2, 6, 1, c("eye.dark")).set(1, 6, 1, c("eye.dark")).box(-1, 6, 2, 0, 6, 2, c("fur.shade"));
    // The hat sits at the back of his head, so that one sees his face from above too.
    v.box(-3, 8, -2, 2, 8, 0, hat).box(-2, 8, 1, 1, 8, 1, hat).box(-2, 9, -1, 1, 9, 0, c("gold.light"));
    return { parts: [v.part("figurine")] };
  },
} satisfies AssetSource;
