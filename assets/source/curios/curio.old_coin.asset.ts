// A gold coin with a hole in its middle that stands on its edge, worn, with a little green on it. Nobody
// remembers where it is good.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.old_coin",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 5, 3]);
    const rows = [".###.", "#ooo#", "#o.o#", "#ooo#", ".###."];
    rows.forEach((row, y) => [...row].forEach((s, x) => s !== "." && v.set(x - 3, 4 - y, 0, c(s === "o" ? "brass.worn" : x < 2 && y < 3 ? "gold.light" : "hive.mid"))));
    v.set(1, 1, 0, c("ore.verdigris"));
    v.set(0, 0, 0, c("ore.verdigris"));
    return { parts: [v.part("coin")] };
  },
} satisfies AssetSource;
