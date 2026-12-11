// An exposed quarry face: two faulted ledges and a copper seam with a patinated lip.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, -3, -16], [15, 25, 15]);
  const rock = c("fieldstone.face"), shadow = c("fieldstone.shadow"), edge = c("fieldstone.edge");
  v.box(-13, -3, -12, 11, 3, 10, shadow);
  v.box(-13, 3, -12, 6, 13, 6, rock);
  v.box(-12, 12, -12, 2, 22, 1, rock);
  v.box(-10, 23, -11, 1, 24, 0, edge);
  v.box(5, 3, -8, 13, 7, 10, rock);
  v.box(7, 8, -7, 12, 8, 8, edge);
  v.box(-12, 2, 7, -5, 5, 12, rock);

  // A single continuous seam steps down the front face and turns the corner.
  const copper = c("ore.copper"), patina = c("ore.verdigris");
  v.box(-12, 10, 5, -6, 12, 7, copper);
  v.box(-5, 8, 5, 0, 10, 7, copper);
  v.box(1, 6, 5, 6, 8, 7, copper);
  v.box(6, 6, 0, 7, 8, 6, copper);
  v.box(-11, 12, 6, -7, 13, 7, patina);
  v.box(1, 8, 6, 3, 8, 7, patina);
  v.box(-5, 9, 7, -4, 10, 7, c("ore.gold"));

  // A darker iron seam crosses the high shoulder. Two chips have fallen at the foot.
  v.box(-12, 16, -2, -3, 17, 1, c("ore.iron_dark"));
  v.box(-2, 17, -2, 2, 19, 1, c("ore.iron"));
  v.box(-3, -1, 10, 0, 2, 13, copper);
  v.box(10, -1, -13, 14, 2, -9, shadow);
  return { parts: [v.part("outcrop")] };
}

export default {
  assetId: "prop.ore_vein",
  version: 2,
  category: "prop",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Quarry ore outcrop: copper seam (verdigris), iron vein, gold flecks (resource node)." },
  build,
} satisfies AssetSource;
