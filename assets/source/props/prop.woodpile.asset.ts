// Split-log woodpile: logs along Z stacked 4-3-2 between two stakes, ring
// ends showing, with a chopping block and axe.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, 0, -8], [15, 20, 7]);
  const log = (cx: number, cy: number, r: number, z0: number, z1: number, seed: number) => {
    for (let z = z0; z <= z1; z++)
      for (let y = Math.floor(cy - r); y <= Math.ceil(cy + r); y++)
        for (let x = Math.floor(cx - r); x <= Math.ceil(cx + r); x++) {
          const d = Math.hypot(x + 0.5 - cx, y + 0.5 - cy);
          if (d > r) continue;
          const end = z === z0 || z === z1;
          const col = end ? (d > r - 1 ? "bark.dark" : d < 1.2 ? "plank.dark" : "plank.light") : ctx.hash3(x, y, z >> 2, seed) < 0.3 ? "bark.light" : d > r - 1 ? "bark.mid" : "bark.dark";
          v.set(x, y, z, c(col));
        }
  };
  const rows = [4, 3, 2];
  let i = 0;
  for (const [row, n] of rows.entries()) {
    for (let k = 0; k < n; k++) {
      const cx = -10.5 + k * 6.6 + row * 3.3;
      log(cx, 3 + row * 5.4, 3, -6 + (i % 2), 5 - ((i + 1) % 2), 900 + i);
      i++;
    }
  }
  for (const x of [-14, 13]) v.box(x, 0, -1, x + 1, 17, 0, (_x, y) => c(y > 15 ? "beam.dark" : "beam.mid"));
  return { parts: [v.part("woodpile")] };
}

export default {
  assetId: "prop.woodpile",
  version: 1,
  category: "prop",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
