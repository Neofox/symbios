import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { flower } from "../lib/deco.ts";

export default {
  assetId: "deco.flower_yellow",
  version: 1,
  category: "flora",
  // Scatter draws deco only up close (scatter.ts), so no baked LODs.
  lods: [],
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => flower(ctx, "flower.yellow", 1103),
} satisfies AssetSource;
