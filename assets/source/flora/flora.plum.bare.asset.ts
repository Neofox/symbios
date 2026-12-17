import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { appleTree } from "../lib/biomes.ts";

export default {
  assetId: "flora.plum.bare",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Leafless plum tree: the trunk and its branches, no crown, fruit or windfalls." },
  build: (ctx) => appleTree({ ...ctx, c: (name) => ctx.c(name === "apple.fruit" ? "berry.dark" : name) }, 9327, true),
} satisfies AssetSource;
