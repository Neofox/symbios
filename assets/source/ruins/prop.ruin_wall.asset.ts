// A short broken stretch of field wall for the upland ruins: coursed blocks on
// a darker footing, a stepped broken top, fallen blocks at its foot and grass
// growing out of the highest course.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";
import { ashlar, ashlarBlock, chipEdges, dropBlock, topAt, weatherRuin, type AshlarOptions } from "../lib/ruins.ts";

const X0 = -23;
const X1 = 22;
const Z0 = -4;
const Z1 = 3;

/** Broken top height (voxels) along the wall: high west end, a deep notch, a middling east end. */
function profile(ctx: BuildContext, x: number): number {
  const t = (x - X0) / (X1 - X0);
  const notch = Math.max(0, 1 - Math.abs(t - 0.6) / 0.2);
  return 25 - t * 7 - notch * 17 + (ctx.noise2(x / 7, 0.5, 5203) - 0.5) * 4;
}

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, -4, -8], [23, 31, 7]);
  const mason: AshlarOptions = { course: 4, len: 10, seed: 5201, y0: -2, footing: 2 };
  const wall = ashlar(ctx, mason);

  // Footing course, one voxel proud of the wall face and sunk into the ground.
  v.box(X0 - 1, -2, Z0 - 1, X1 + 1, 1, Z1 + 1, wall);
  // The wall: a block survives while its course sits under the broken profile.
  for (let z = Z0; z <= Z1; z++)
    for (let x = X0; x <= X1; x++)
      for (let y = 2; y <= 27; y++) {
        const [bx, course] = ashlarBlock(mason, x, y, z);
        const bx0 = bx * mason.len - ((course & 1) * Math.floor(mason.len / 2) + (((course % 3) + 3) % 3) * 2);
        const centre = Math.min(X1, Math.max(X0, bx0 + mason.len / 2));
        const courseTop = -2 + (course + 1) * mason.course;
        if (courseTop > Math.max(10, profile(ctx, centre) + 1.5)) continue; // never below 0.6 m
        v.set(x, y, z, wall);
      }
  // A missing face block low on the south side and one on the north.
  v.box(-6, 8, Z1 - 1, 1, 12, Z1, 0);
  v.box(10, 3, Z0, 15, 7, Z0 + 1, 0);

  chipEdges(ctx, v, 5204, 0.25, true);

  // Fallen blocks at its foot, mostly under the notch where they came from.
  const tones = ["ruin.mid", "ruin.light", "ruin.dark", "ruin.mid", "ruin.deep"];
  const drops: [number, number, number, number, number, boolean][] = [
    [2, 4, 8, 4, 4, true],
    [10, 5, 6, 3, 3, true],
    [7, 4, 5, 3, 3, false],
    [-2, -8, 6, 4, 4, false],
    [12, -8, 9, 5, 4, false],
    [18, -7, 4, 3, 3, false],
    [-18, 5, 4, 3, 3, false],
    [-14, -8, 3, 2, 3, false],
    [5, 6, 3, 2, 2, true],
  ];
  for (const [i, [x, z, sx, sy, sz, big]] of drops.entries())
    dropBlock(v, x, z, sx, sy, sz, c(tones[(i * 3 + (big ? 0 : 2)) % tones.length]!), 1, 31);

  weatherRuin(ctx, v, { seed: 5207, moss: 3, mossVar: 8, lichen: 0.55, y0: -2, foot: 2 });

  // Grass growing out of the top courses and at the foot.
  for (let x = X0; x <= X1; x += 1)
    for (let z = Z0; z <= Z1; z++) {
      if (ctx.noise2(x / 4, z / 4, 5208) < 0.74 || ctx.hash3(x, 1, z, 5208) < 0.6) continue;
      const y = topAt(v, x, z, 0, 31);
      if (y < 6) continue;
      const tall = ctx.hash3(x, 0, z, 5209);
      v.set(x, y + 1, z, c(tall < 0.4 ? "tuft.light" : "tuft.mid"));
      if (tall < 0.25) v.set(x, y + 2, z, c("tuft.light"));
    }
  return { parts: [v.part("wall")] };
}

export default {
  assetId: "prop.ruin_wall",
  version: 1,
  category: "prop",
  footprint: { width: 6, depth: 2 },
  blocksNavigation: true,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Broken field wall for the upland ruins: 3 m long, 0.5 m thick, stepped top 0.6–1.6 m, fallen blocks at its foot.",
  },
  build,
} satisfies AssetSource;
