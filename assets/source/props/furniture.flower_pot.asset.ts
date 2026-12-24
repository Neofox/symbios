// A clay pot with three flowers in it that nod in the wind.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.flower_pot",
  version: 1,
  category: "furniture",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const pot = new Vol(ctx, [-4, 0, -4], [3, 6, 3]);
    pot.cyl(0, 0, (y) => (y > 4 ? 3.6 : y > 2 ? 3.1 : 2.3), 0, 6, (_x, y) => c(y > 4 ? "clay.light" : y === 4 ? "clay.dark" : "clay.brick"));
    pot.cyl(0, 0, 2.3, 6, 6, c("soil.wet")).cyl(0, 0, 3.1, 0, 0, (x, _y, z) => (Math.hypot(x + 0.5, z + 0.5) < 2.4 ? -1 : c("clay.dark")));
    const plant = new Vol(ctx, [-4, 7, -4], [3, 18, 3]);
    const leaf = c("fern.mid"), young = c("fern.light");
    plant.box(-1, 7, -1, -1, 15, -1, leaf).box(1, 7, 1, 1, 11, 1, leaf).box(-2, 7, 1, -2, 9, 1, leaf);
    plant.box(-4, 8, -1, -2, 8, 0, young).box(0, 10, -2, 2, 10, -1, young).box(1, 7, -1, 3, 7, 0, leaf).box(-3, 11, -2, -2, 11, -1, leaf).box(-1, 7, 2, 0, 7, 3, young);
    /** An open flower that looks up and a little to the front: petals around a middle. */
    const bloom = (x: number, y: number, z: number, petal: string, wide: number) => {
      plant.box(x - wide, y, z, x + wide, y, z, c(petal)).box(x, y, z - wide, x, y, z + wide, c(petal));
      if (wide > 1) plant.box(x - 1, y, z - 1, x + 1, y, z + 1, c(petal)).box(x - 1, y - 1, z + 1, x + 1, y - 1, z + 1, c(petal)).box(x - 1, y + 1, z - 1, x + 1, y + 1, z - 1, c(petal));
      plant.set(x, y + 1, z, c("flower.center"));
      plant.set(x, y, z, leaf);
    };
    bloom(-1, 16, -1, "flower.pink", 2);
    bloom(1, 12, 1, "flower.white", 1);
    bloom(-2, 10, 1, "flower.yellow", 1);
    return { parts: [pot.part("pot"), plant.part("plant", { sway: { fromY: 0, ramp: 8 } })] };
  },
} satisfies AssetSource;
