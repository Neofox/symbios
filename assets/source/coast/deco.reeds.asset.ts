// A marsh reed clump: single-voxel stalks fanning out from a tight root, dry
// tips, a few dead stalks and three cattails. Laid out by hand so the
// silhouette reads as a fan and the triangle count stays tiny.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

// [x, z, height, bend height, bend dx, bend dz, dry tip length, all dry]
type Reed = [number, number, number, number, number, number, number, boolean];

const REEDS: Reed[] = [
  [0, 0, 14, 0, 0, 0, 4, false],
  [-2, -1, 12, 7, 0, -1, 3, false],
  [2, 0, 13, 8, 1, 0, 3, false],
  [0, 2, 11, 6, 0, 1, 3, false],
  [0, -3, 10, 6, 0, -1, 3, false],
  [3, 3, 9, 0, 0, 0, 9, true],
  [-3, 1, 8, 0, 0, 0, 8, true],
  [3, -3, 9, 0, 0, 0, 2, false],
  [-2, 3, 10, 0, 0, 0, 3, false],
];

// [x, z, stem height]: a 2 × 4 × 2 brown head on top, a dry tip above it.
const CATTAILS: [number, number, number][] = [
  [-5, -2, 8],
  [4, 0, 6],
  [1, 5, 9],
];

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-8, 0, -8], [7, 19, 7]);
  const mid = c("reed.mid");
  const dry = c("reed.dry");
  const head = c("cattail.head");
  for (const [x, z, h, bend, dx, dz, tip, dead] of REEDS) {
    for (let y = 0; y < h; y++) {
      const off = bend > 0 && y >= bend;
      v.set(x + (off ? dx : 0), y, z + (off ? dz : 0), dead || y >= h - tip ? dry : mid);
    }
  }
  for (const [x, z, h] of CATTAILS) {
    v.box(x, 0, z, x, h - 1, z, mid);
    v.box(x, h, z, x + 1, h + 3, z + 1, head);
    v.set(x, h + 4, z, dry);
  }
  return { parts: [v.part("reeds", { sway: { fromY: 0, ramp: 14 } })] };
}

export default {
  assetId: "deco.reeds",
  version: 1,
  category: "flora",
  // Scatter draws deco only up close, so no baked LODs.
  lods: [],
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Marsh reed clump with cattails (shore and marsh scatter)." },
  build,
} satisfies AssetSource;
