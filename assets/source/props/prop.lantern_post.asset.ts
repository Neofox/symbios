// A lantern post: stone foot, square timber post, an arm toward +Z and a
// hanging iron lantern with a warm emissive core and a night light hint.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-4, 0, -4], [3, 34, 10]);
  v.box(-3, 0, -3, 2, 1, 2, c("stone.dark"));
  v.box(-2, 2, -2, 1, 3, 1, c("stone.mid"));
  v.box(-1, 4, -1, 1, 30, 1, c("beam.mid"));
  v.box(-1, 29, 1, 1, 31, 9, c("beam.dark"));
  for (let step = 0; step < 4; step++) v.box(0, 24 + step, 1 + step, 0, 25 + step, 2 + step, c("beam.mid"));
  // A stepped iron cap over amber panes and a low, solid oil reservoir.
  v.set(0, 28, 7, c("iron.mid"));
  v.box(-1, 27, 6, 1, 27, 8, c("iron.mid"));
  v.box(-3, 26, 4, 3, 26, 10, c("iron.mid"));
  v.box(-2, 21, 5, 2, 25, 9, c("lantern.glow"));
  for (const x of [-2, 2]) for (const z of [5, 9]) v.box(x, 21, z, x, 25, z, c("iron.mid"));
  v.box(-2, 19, 5, 2, 20, 9, c("iron.mid"));
  return {
    parts: [v.part("post"), { name: "lantern_light", at: [0.5, 24.5, 7.5], hints: { light: { color: "#ffd37c", intensity: 3.1, distance: 6.5 } } }],
  };
}

export default {
  assetId: "prop.lantern_post",
  version: 2,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
