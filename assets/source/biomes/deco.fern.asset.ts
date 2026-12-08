import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { fern } from "../lib/biomes.ts";

export default {
  assetId: "deco.fern",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  // Scatter draws deco only up close, so no baked LODs.
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Forest-floor fern clump, about 0.5 m." },
  build: (ctx) => fern(ctx, 2351),
} satisfies AssetSource;
