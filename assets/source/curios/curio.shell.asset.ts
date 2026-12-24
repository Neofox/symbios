// A scallop on the beach, with ribs of cream and pink. Larger than life, like all finds, so that one spots it.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.shell",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 2, 3]);
    // The fan opens to the front, from the hinge at the back.
    const rows = ["..###..", ".#####.", "#######", "#######", ".#####."];
    const rib = (x: number) => c(x % 2 ? "cheek.blush" : "cloth.cream");
    rows.forEach((row, z) => [...row].forEach((s, x) => s === "#" && v.set(x - 4, 0, z - 2, rib(x))));
    v.box(-3, 1, 0, 1, 1, 1, (x) => rib(x + 4)).box(-2, 1, -1, 0, 1, -1, (x) => rib(x + 4)).set(-1, 2, 0, rib(3));
    v.box(-2, 0, -3, 0, 0, -3, c("fur.shade"));
    return { parts: [v.part("shell")] };
  },
} satisfies AssetSource;
