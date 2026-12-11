// Two stacked crates, a third beside them and a grain sack.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-8, 0, -8], [7, 24, 7]);
  const crate = (x0: number, y0: number, z0: number, s: number) => {
    for (let z = z0; z < z0 + s; z++)
      for (let y = y0; y < y0 + s; y++)
        for (let x = x0; x < x0 + s; x++) {
          const ex = [x === x0 || x === x0 + s - 1, y === y0 || y === y0 + s - 1, z === z0 || z === z0 + s - 1].filter(Boolean).length;
          const diag = (x - x0 === y - y0 || z - z0 === y - y0) && ex >= 1;
          v.set(x, y, z, c(ex >= 2 ? "beam.dark" : diag ? "beam.mid" : (y - y0) % 3 === 0 ? "plank.dark" : "plank.mid"));
        }
  };
  crate(-7, 0, -6, 8);
  crate(-6, 8, -5, 7);
  crate(1, 0, -2, 6);
  v.ell(4, 7.5, 1, 2.6, 2.4, 2.4, (x, y, z) => c(ctx.hash3(x, y, z, 7) < 0.7 ? "cloth.cream" : "straw.mid"));
  v.box(4, 10, 1, 4, 10, 1, c("straw.dark"));
  return { parts: [v.part("crates")] };
}

export default {
  assetId: "prop.crate_stack",
  version: 2,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
