// A crate that the sea has thrown up: grey slats with gaps between them, a rope around it and seaweed over one
// corner.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "curio.crate",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 7, 3]);
    v.box(-4, 0, -4, 2, 5, 2, c("cave.dark"));
    const slat = (_x: number, y: number) => c(y === 0 || y === 3 ? "driftwood.light" : "driftwood.mid");
    // Slats with a gap after every second row, and a post on each corner.
    for (const y of [0, 1, 3, 4]) v.box(-4, y, -4, 2, y, 2, slat);
    for (const x of [-4, 2]) for (const z of [-4, 2]) v.box(x, 0, z, x, 5, z, c("driftwood.dark"));
    v.box(-4, 5, -4, 2, 5, 2, (_, __, z) => c(z % 3 === 0 ? "driftwood.dark" : z % 3 === -1 || z % 3 === 2 ? "driftwood.light" : "driftwood.mid"));
    // The rope goes over it, and its end lies in the sand.
    v.box(-2, 6, -4, -2, 6, 3, c("rope.mid")).box(-2, 0, 3, -2, 5, 3, c("rope.mid")).box(-3, 5, 3, -1, 5, 3, c("rope.mid"));
    v.box(-2, 0, 3, 0, 0, 3, c("rope.mid"));
    // Seaweed, a mussel and a barnacle.
    const weed = c("seaweed"), pale = c("forest.moss");
    v.box(1, 6, 0, 2, 6, 2, weed).set(0, 6, 1, weed).set(2, 6, -1, pale).set(1, 7, 1, pale);
    v.box(3, 4, 0, 3, 6, 0, pale).box(3, 2, 1, 3, 6, 1, weed).box(3, 5, 2, 3, 6, 2, weed);
    v.box(1, 2, 3, 1, 6, 3, weed).box(2, 5, 3, 2, 6, 3, pale);
    v.set(0, 1, 3, c("study_stone_8")).set(3, 0, -2, c("barnacle")).set(-3, 1, 3, c("barnacle"));
    return { parts: [v.part("crate")] };
  },
} satisfies AssetSource;
