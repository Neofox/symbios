// Pitch torch in a footed iron socket with flax binding.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "material.torch",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 20, 3]);
    v.cyl(0, 0, 3.8, 0, 1, c("rock.dark")).cyl(0, 0, 2.4, 2, 3, c("iron.mid"));
    v.box(-1, 4, -1, 0, 12, 0, c("hull.light"));
    v.cyl(0, 0, 2.3, 11, 14, (_x, y) => c(y === 12 ? "rope.mid" : "iron.mid"));
    v.cyl(0, 0, 2.6, 15, 16, c("carrot.orange")).box(-2, 16, -1, 1, 17, 1, c("glass.glow"));
    v.box(-1, 17, 0, 0, 18, 1, c("lantern.glow")).box(0, 19, 0, 0, 20, 0, c("glass.glow"));
    return { parts: [
      v.part("torch"),
      { name: "flame", at: [0, 18, 0], hints: { light: { color: "#ffba68", intensity: 2, distance: 3 } } },
    ] };
  },
} satisfies AssetSource;
