// A starfish, orange, with a pale spot on each of its five arms.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.starfish",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 1, 3]);
    const rows = ["...#...", "...#...", "###o###", ".oOOOo.", "..OOO..", ".#o.o#.", "##...##"];
    rows.forEach((row, z) => [...row].forEach((s, x) => {
      if (s === ".") return;
      v.set(x - 4, 0, z - 4, c(s === "o" ? "dune.light" : Math.hypot(x - 3, z - 3) > 3.1 ? "carrot.dark" : "carrot.orange"));
      if (s === "O") v.set(x - 4, 1, z - 4, c("carrot.orange"));
    }));
    return { parts: [v.part("starfish")] };
  },
} satisfies AssetSource;
