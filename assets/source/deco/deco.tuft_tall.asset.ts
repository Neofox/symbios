import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { tuft } from "../lib/deco.ts";

export default {
  assetId: "deco.tuft_tall",
  version: 1,
  category: "flora",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => tuft(ctx, 1102, true),
} satisfies AssetSource;
