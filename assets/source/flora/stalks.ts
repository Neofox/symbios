import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

// Compact garden clumps with blue flax blossoms or staggered ears of grain.
export function stalks(crop: "flax" | "wheat"): AssetSource {
  return {
    assetId: `flora.${crop}`,
    version: 1,
    category: "flora",
    footprint: { width: 2, depth: 2 },
    blocksNavigation: false,
    provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
    build(ctx) {
      const { c } = ctx;
      const stages = ["seed", "sprout", "young", "mature", "fruiting", "withered"] as const;
      return {
        parts: stages.map((growthStage, i) => {
          const v = new Vol(ctx, [-6, 0, -6], [6, 15, 6]);
          const dry = i === 5 || (i >= 3 && crop === "wheat");
          for (const [x, z, offset] of [[-3, -2, 1], [1, -3, 0], [3, 1, 2], [-2, 3, 0], [0, 0, 2]] as const) {
            const h = [0, 2, 6, 9, 10, 1][i]! + (i > 0 ? offset : 0);
            v.box(x, 0, z, x, h, z, c(i === 0 || dry ? "straw.dark" : "carrot.leaf"));
            if (h > 1) v.set(x + 1, Math.floor(h / 2), z, c(dry ? "straw.mid" : "carrot.leaf_light"));
            if (i !== 3 && i !== 4) continue;
            if (crop === "wheat") {
              v.box(x, h, z, x, h + 3, z, c("straw.mid"));
              v.set(x - 1, h, z, c("straw.mid"));
              v.set(x + 1, h + 1, z, c("straw.mid"));
            } else {
              v.box(x - 1, h, z, x + 1, h, z, c("flower.blue"));
              v.box(x, h, z - 1, x, h, z + 1, c("flower.blue"));
              v.set(x, h + 1, z, c("straw.mid"));
            }
          }
          return v.part(`stage_${growthStage}`, { hints: { variant: { growthStage } } });
        }),
      };
    },
  };
}
