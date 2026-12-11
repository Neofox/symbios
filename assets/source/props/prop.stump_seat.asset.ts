// An old stump used as a seat: bark sides, ringed top, moss and a mushroom.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-8, 0, -8], [7, 9, 7]);
  v.cyl(0, 0, (y) => (y < 1 ? 6.4 : 5.6), 0, 6, (x, y, z) => {
    const d = Math.hypot(x + 0.5, z + 0.5);
    if (y === 6) return c(d > 4.6 ? "bark.dark" : Math.floor(d) % 2 === 0 ? "plank.light" : "plank.mid");
    if (z < -3 && y < 3 && ctx.hash3(x, y, z, 5) < 0.6) return c("stone.moss");
    return c(Math.floor(Math.atan2(z, x) * 3 + y * 0.3) % 2 === 0 ? "bark.dark" : "bark.mid");
  });
  for (const [dx, dz] of [
    [7, 1],
    [-7, -2],
    [1, -7],
  ] as [number, number][])
    v.box(Math.min(dx, 0) === 0 ? dx - 1 : dx, 0, dz, Math.min(dx, 0) === 0 ? dx : dx + 1, 1, dz + 1, c("bark.mid"));
  v.box(4, 0, 4, 4, 1, 4, c("mushroom.stem"));
  v.box(3, 2, 3, 5, 2, 5, c("mushroom.cap"));
  v.set(4, 2, 4, c("mushroom.spot"));
  return { parts: [v.part("stump")] };
}

export default {
  assetId: "prop.stump_seat",
  version: 2,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
