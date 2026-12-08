// A weathered standing stone of the stone circle (east hill), carved with the
// spiral glyph that glows faintly at night. Exemplar for the ruins set.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";
import { standingStone } from "../lib/ruins.ts";

function build(ctx: BuildContext): BuildResult {
  const v = new Vol(ctx, [-12, 0, -9], [14, 44, 9]);
  standingStone(ctx, v, { height: 40, halfWidth: 7, halfDepth: 4, lean: 0.06, glyph: true, seed: 3101 });
  return { parts: [v.part("stone")] };
}

export default {
  assetId: "prop.standing_stone",
  version: 1,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Stone circle monolith (POI: stone_circle)." },
  build,
} satisfies AssetSource;
