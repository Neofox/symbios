// A crossroads signpost with two arrow boards.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-12, 0, -12], [12, 28, 12]);
  v.box(-1, 0, -1, 0, 25, 0, (_x, y) => c(y > 24 ? "beam.dark" : "beam.mid"));
  v.box(-2, 0, -2, 1, 1, 1, c("stone.mid"));
  // Board pointing +X (east) and one pointing -Z (north).
  for (let x = 1; x <= 10; x++)
    for (let y = 19; y <= 22; y++) {
      const tip = x === 10 && (y === 19 || y === 22);
      if (tip) continue;
      v.set(x, y, 0, c((x === 3 || x === 6 || x === 8) && (y === 20 || y === 21) ? "beam.dark" : "plank.light"));
    }
  for (let z = -10; z <= -1; z++)
    for (let y = 13; y <= 16; y++) {
      const tip = z === -10 && (y === 13 || y === 16);
      if (tip) continue;
      v.set(-1, y, z, c((z === -3 || z === -5 || z === -8) && (y === 14 || y === 15) ? "beam.dark" : "plank.mid"));
    }
  return { parts: [v.part("signpost")] };
}

export default {
  assetId: "prop.signpost",
  version: 2,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
