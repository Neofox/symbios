// Five split timbers stacked between retaining stakes.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, 0, -8], [15, 20, 7]);
  // Hewn timber: a flat cut at each end and a single exposed sapwood face.
  for (const [x, y, z] of [[-11, 0, -6], [-2, 0, -5], [7, 0, -7], [-7, 6, -5], [2, 6, -6]] as const) {
    v.box(x, y, z, x + 7, y + 5, z + 12, c("bark.mid"));
    v.box(x + 1, y + 5, z + 1, x + 6, y + 5, z + 11, c("plank.mid"));
    for (const end of [z, z + 12]) v.box(x + 1, y + 1, end, x + 6, y + 4, end, c("plank.light"));
  }
  for (const x of [-14, 14]) v.box(x, 0, -1, x + 1, 13, 1, c("beam.dark"));
  return { parts: [v.part("woodpile")] };
}

export default {
  assetId: "prop.woodpile",
  version: 2,
  category: "prop",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
