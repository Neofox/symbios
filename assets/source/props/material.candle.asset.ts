// A short resin candle with a melted lip, brass saucer and curled handle.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "material.candle",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 10, 3]);
    v.cyl(0, 0, 2.9, 0, 0, c("ore.copper")).cyl(0, 0, 3.6, 1, 1, c("brass.worn"));
    v.box(2, 2, 0, 3, 3, 0, c("ore.copper"));
    v.cyl(0, 0, 1.9, 2, 6, c("trim.cream")).box(-1, 5, 1, -1, 6, 2, c("cloth.cream"));
    v.set(0, 7, 0, c("eye.dark"));
    v.box(-1, 8, 0, 0, 9, 0, c("lantern.glow")).set(0, 10, 0, c("glass.glow"));
    return { parts: [
      v.part("candle"),
      { name: "flame", at: [0, 9, 0], hints: { light: { color: "#ffd585", intensity: 0.8, distance: 1.5 } } },
    ] };
  },
} satisfies AssetSource;
