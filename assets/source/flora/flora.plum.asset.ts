import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { appleTree } from "../lib/biomes.ts";

export default {
  assetId: "flora.plum",
  version: 2,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => appleTree({ ...ctx, c: (name) => ctx.c(name === "apple.fruit" ? "berry.dark" : name) }, 9327),
} satisfies AssetSource;
