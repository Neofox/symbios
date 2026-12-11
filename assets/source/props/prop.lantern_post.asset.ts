// A lantern post: stone foot, square timber post, an arm toward +Z and a
// hanging iron lantern with a warm emissive core and a night light hint.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-6, 0, -4], [6, 36, 15]);
  v.box(-3, 0, -3, 3, 2, 3, c("fieldstone.shadow"));
  v.box(-2, 3, -2, 2, 5, 2, c("fieldstone.face"));
  v.box(-2, 5, -2, 1, 32, 1, c("plank.dark"));
  v.box(-2, 30, -2, 1, 33, 12, c("beam.dark"));
  v.box(-2, 25, 1, 1, 28, 3, c("plank.mid"));
  v.box(-2, 28, 2, 1, 30, 5, c("plank.mid"));
  v.box(-1, 28, 8, 1, 30, 10, c("iron.mid"));
  v.box(-3, 26, 6, 3, 28, 12, c("iron.mid"));
  v.box(-5, 25, 4, 5, 26, 14, c("iron.light"));
  v.box(-5, 24, 4, 5, 24, 14, c("iron.mid"));
  v.box(-3, 16, 6, 3, 23, 12, c("lantern.glow"));
  for (const x of [-4, 3]) for (const z of [5, 12]) {
    v.box(x, 15, z, x + 1, 24, z + 1, c("beam.dark"));
  }
  v.box(-4, 13, 5, 4, 15, 13, c("plank.dark"));
  v.box(-3, 12, 6, 3, 12, 12, c("beam.dark"));
  return {
    parts: [v.part("post"), { name: "lantern_light", at: [0.5, 20, 9.5], hints: { light: { color: "#ffd37c", intensity: 3.1, distance: 6.5 } } }],
  };
}

export default {
  assetId: "prop.lantern_post",
  version: 3,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
