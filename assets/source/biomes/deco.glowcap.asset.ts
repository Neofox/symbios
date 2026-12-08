import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { glowcapCluster } from "../lib/biomes.ts";

export default {
  assetId: "deco.glowcap",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  // Scatter draws deco only up close, so no baked LODs.
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Cluster of small glowing mushrooms, about 0.3 m (mushroom glade)." },
  build: (ctx) => glowcapCluster(ctx),
} satisfies AssetSource;
