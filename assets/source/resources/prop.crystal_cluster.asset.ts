// Glowing crystals growing out of a rock knuckle at the cave mouth: one tall
// hexagonal prism and a ring of smaller ones splayed outward. Faceted colour
// (one lit face per prism, light tips) and dark roots where they meet the rock.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { type V3, Vol } from "../lib/kit.ts";
import { cbox, crystalPrism, fillSdf, rough, shadeRock, union } from "../lib/resources.ts";

const SEED = 4301;

// [base, lean (x, z per voxel of height), radius, height]
const PRISMS: [V3, [number, number], number, number][] = [
  [[0, 0, -1], [0.05, -0.06], 3, 20],
  [[2, 1, 1], [0.42, 0.12], 2, 12],
  [[-2, 1, 1], [-0.4, 0.22], 2, 11],
  [[0, 0, 3], [0.06, 0.38], 1.5, 9],
  [[-2, 0, -3], [-0.3, -0.32], 2, 10],
  [[3, 0, -3], [0.45, -0.28], 1.5, 7],
];

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-8, -4, -8], [7, 23, 7]);
  const ROCK = c("rock.mid");
  const rock = rough(ctx, union(cbox([-7, -4, -6], [6, 3, 6], 4, 2, 2), cbox([-6, -4, -7], [2, 5, 1], 2, 2, 2)), 1, 5, SEED);
  fillSdf(ctx, v, (x, y, z) => (y < -3 ? 1 : rock(x, y, z)), 2, ROCK, 0.1, SEED);
  shadeRock(ctx, v, {
    seed: SEED,
    only: ROCK,
    ground: -3,
    baseBand: 4,
    top: [
      ["rock.light", 2],
      ["rock.mid", 1],
    ],
    body: [
      ["rock.mid", 3],
      ["rock.dark", 2],
    ],
    base: [
      ["rock.dark", 2],
      ["rock.deep", 1],
    ],
  });

  const dark = c("crystal.dark");
  const mid = c("crystal.mid");
  const light = c("crystal.light");
  for (const [a, lean, r, h] of PRISMS)
    crystalPrism(v, a, lean, r, h, (t, dx, dz, rr, tip) => {
      if (t < 3) return dark;
      if (tip) return t === h - 1 || dx - dz > 0 ? light : mid;
      // One lit facet down the front-left edge, a darker one at the back.
      if (dz - dx >= rr - 0.5) return light;
      if (dx - dz >= rr + 0.5) return dark;
      return mid;
    });

  // Dark crystal roots spread a little into the rock around each prism.
  for (const [a] of PRISMS) v.box(a[0] - 3, a[1] - 1, a[2] - 3, a[0] + 2, a[1] + 1, a[2] + 2, (x, y, z) => (v.get(x, y, z) !== 0 && v.get(x, y + 1, z) === 0 ? dark : -1));
  return { parts: [v.part("crystals")] };
}

export default {
  assetId: "prop.crystal_cluster",
  version: 2,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Glowing crystal cluster on rock (cave mouth resource node; emissive at night)." },
  build,
} satisfies AssetSource;
