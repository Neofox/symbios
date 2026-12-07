// A lantern post: stone foot, square timber post, an arm toward +Z and a
// hanging iron lantern with a warm emissive core and a night light hint.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-4, 0, -4], [3, 34, 10]);
  v.box(-3, 0, -3, 2, 2, 2, pick(ctx, [["stone.mid", 3], ["stone.light", 2], ["stone.moss", 1]], 11));
  v.box(-1, 3, -1, 0, 31, 0, (_x, y) => c(y % 9 === 0 ? "beam.dark" : "beam.mid"));
  v.box(-1, 30, 1, 0, 31, 8, c("beam.dark"));
  v.box(-1, 32, -1, 0, 32, 0, c("beam.dark"));
  // Lantern hanging from the arm.
  v.set(0, 29, 7, c("iron.mid"));
  v.box(-1, 28, 6, 1, 28, 8, c("iron.mid"));
  v.box(-1, 22, 6, 1, 27, 8, (x, y, z) => (x !== 0 && z !== 7 ? c("iron.mid") : y === 22 ? c("iron.mid") : c("lantern.glow")));
  v.box(0, 21, 7, 0, 21, 7, c("iron.mid"));
  return {
    parts: [v.part("post"), { name: "lantern_light", at: [0.5, 24.5, 7.5], hints: { light: { color: "#ffd37c", intensity: 1.6, distance: 6.5 } } }],
  };
}

export default {
  assetId: "prop.lantern_post",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
