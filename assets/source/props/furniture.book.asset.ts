// A book that lies on whatever is below it: shut while its pages are blank, and open once something is
// written in it. The renderer shows one of its two parts.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.book",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const shut = new Vol(ctx, [-3, 0, -4], [2, 2, 3]);
    shut.box(-3, 0, -4, 2, 2, 3, c("scarf.rust")).box(-2, 1, -4, 2, 1, 3, c("cloth.cream")).box(-3, 1, -4, -3, 1, 3, c("maple.dark"));
    shut.box(0, 2, -4, 0, 2, 3, c("brass.worn")).set(0, 1, 3, c("brass.worn"));
    const open = new Vol(ctx, [-4, 0, -3], [3, 1, 3]);
    open.box(-4, 0, -3, 3, 0, 2, c("scarf.rust")).box(-4, 1, -3, 3, 1, 2, c("cloth.cream")).box(-1, 1, -3, -1, 1, 2, c("trim.cream"));
    // Lines of writing, and a ribbon.
    for (const [z, x0, x1] of [[-2, -3, -2], [0, -4, -2], [-2, 0, 2], [0, 1, 2]] as const) open.box(x0, 1, z, x1, 1, z, c("ruin.dark"));
    open.set(0, 0, 3, c("brass.worn"));
    return { parts: [shut.part("shut"), open.part("open")] };
  },
} satisfies AssetSource;
