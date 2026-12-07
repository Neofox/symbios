// One cell of a timber footbridge, repeated along TerrainData.bridges. The
// deck's top is at the pivot (the bridge's deck height, level with the banks);
// the bridge runs along Z at rotation 0. Posts at the -Z edge of every span,
// so consecutive spans give a post every metre and the far bank gets its own.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-8, -26, -8], [7, 12, 7]);
  const plank = pick(
    ctx,
    [
      ["plank.mid", 5],
      ["plank.light", 2],
      ["plank.dark", 2],
    ],
    731,
    1,
  );
  // Deck: planks across the bridge (2 voxels wide each), with a few gaps and worn ends.
  for (let z = -8; z <= 7; z += 2) {
    const gap = ctx.hash3(0, 0, z, 732) < 0.12;
    const tone = plank(0, 0, z);
    const shift = ctx.hash3(1, 0, z, 733) < 0.5 ? 0 : 1;
    v.box(-6 - shift, -2, z, 5 + (1 - shift), -1, gap ? z : z + 1, tone);
  }
  // Stringers under the deck.
  v.box(-5, -4, -8, -4, -3, 7, c("beam.dark"));
  v.box(3, -4, -8, 4, -3, 7, c("beam.dark"));
  // Piles at the -Z edge, down into the river bed, with a darker wet band.
  for (const x of [-6, 4]) v.box(x, -26, -8, x + 1, -3, -7, (_x, y) => c(y < -12 ? "plank.dark" : "beam.mid"));
  // Railing: a post at the -Z edge each side, rails along the span.
  for (const x of [-8, 6]) {
    v.box(x, -2, -8, x + 1, 11, -7, c("beam.mid"));
    v.box(x, 10, -8, x + 1, 11, 7, c("beam.dark"));
    v.box(x, 5, -8, x + 1, 5, 7, c("beam.mid"));
  }
  // Rope lashings at the post tops.
  for (const x of [-8, 6]) v.box(x, 9, -8, x + 1, 9, -7, c("rope.mid"));
  return { parts: [v.part("span")] };
}

export default {
  assetId: "prop.bridge_span",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Footbridge segment over water (TerrainData.bridges); the deck is walkable." },
  build,
} satisfies AssetSource;
