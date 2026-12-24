// A cake of two layers with berries between them and on top. One piece is already gone (heldItem "food.cake").
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "item.food.cake",
  version: 1,
  category: "item",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, -3, -4], [3, 3, 3]);
    const round = (y: number, name: string) => v.box(-3, y, -4, 2, y, 3, c(name)).box(-4, y, -3, 3, y, 2, c(name));
    for (const [y, name] of [[-3, "roof.light"], [-2, "straw.mid"], [-1, "giant.cap"], [0, "straw.mid"], [1, "mushroom.spot"]] as const) round(y, name);
    // The icing runs down here and there.
    for (const [x, z] of [[-4, -1], [-3, 3], [-1, 3], [3, -2], [1, -4], [-2, -4]] as const) v.box(x, 0, z, x, 0, z, c("mushroom.spot"));
    v.set(-1, -1, 3, c("mushroom.spot")).set(3, -1, -2, c("mushroom.spot"));
    v.box(1, -3, 0, 3, 1, 3, 0);
    for (const [x, z] of [[-3, -1], [-1, -3], [1, -2], [-2, 1]] as const) v.set(x, 2, z, c("giant.cap"));
    v.box(-1, 2, -1, 0, 2, 0, c("giant.cap")).set(-1, 3, 0, c("lily.pad"));
    return { parts: [v.part("cake")] };
  },
} satisfies AssetSource;
