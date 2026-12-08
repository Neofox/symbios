// A quarry outcrop: a terraced, chamfered rock mass crossed by a copper seam
// (with a verdigris patina) and a steeper iron vein, a few gold flecks; ore
// nuggets stand proud of the faces and loose chunks lie at the foot.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { type V3, Vol } from "../lib/kit.ts";
import { cbox, fillSdf, noise3, rough, shadeRock, union } from "../lib/resources.ts";

const SEED = 4201;

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, -4, -16], [15, 31, 15]);
  const ROCK = c("rock.mid");
  // Terraced mass: a wide base, a taller block set back on it, a low slab in front.
  const shape = rough(
    ctx,
    union(
      cbox([-13, -4, -13], [9, 13, 7], 6, 4, 4),
      cbox([-13, 8, -14], [3, 25, 2], 4, 4, 6),
      cbox([1, -4, -4], [14, 7, 12], 4, 4, 4),
      cbox([-14, -4, 4], [-6, 3, 12], 2, 2, 2),
    ),
    0.8,
    12,
    SEED,
  );
  fillSdf(ctx, v, (x, y, z) => (y < -3 ? 1 : shape(x, y, z)), 2, ROCK, 0.08, SEED);

  // Veins run through the whole mass (several voxels deep) so the LODs keep them.
  const band = (n: V3, d0: number, x: number, y: number, z: number, seed: number) => {
    const k = Math.hypot(n[0], n[1], n[2]);
    const d = (n[0] * (x + 0.5) + n[1] * (y + 0.5) + n[2] * (z + 0.5)) / k - d0;
    return Math.abs(d + (noise3(ctx, x / 6, y / 6, z / 6, seed) - 0.5) * 4);
  };
  const copper = c("ore.copper");
  const verdigris = c("ore.verdigris");
  const iron = c("ore.iron");
  const ironDark = c("ore.iron_dark");
  const gold = c("ore.gold");
  v.each((x, y, z, col) => {
    if (col !== ROCK) return -1;
    if (band([1, -1, 0.8], -12.6, x, y, z, SEED + 1) < 1.6) return copper;
    const fe = band([1, 0.9, -1], -0.8, x, y, z, SEED + 2);
    if (fe < 0.5) return ironDark;
    if (fe < 1.3) return iron;
    return -1;
  });

  // Nuggets: 2-voxel cubes standing proud of the vein faces.
  const nuggets: [number, number, number, number][] = [];
  v.each((x, y, z, col) => {
    if ((col !== copper && col !== iron && col !== ironDark) || x & 1 || y & 1 || z & 1) return -1;
    if (ctx.hash3(x >> 1, y >> 1, z >> 1, SEED + 3) > 0.16) return -1;
    for (const [dx, dy, dz] of [
      [0, 0, 2],
      [2, 0, 0],
      [-2, 0, 0],
      [0, 0, -2],
    ] as V3[]) {
      if (v.get(x + dx, y + dy, z + dz) === 0 && v.get(x + dx + 1, y + dy + 1, z + dz) === 0) {
        nuggets.push([x + dx, y + dy, z + dz, col === copper ? copper : iron]);
        break;
      }
    }
    return -1;
  });
  for (const [x, y, z, col] of nuggets) v.box(x, y, z, x + 1, y + 1, z + 1, col);

  // Patina on the copper's exposed tops and in clustered patches on its faces.
  v.each((x, y, z, col) => {
    if (col !== copper) return -1;
    return ctx.hash3(x >> 2, y >> 2, z >> 2, SEED + 4) < 0.35 ? verdigris : -1;
  });

  shadeRock(ctx, v, {
    seed: SEED,
    only: ROCK,
    ground: -3,
    baseBand: 6,
    top: [
      ["stone.light", 3],
      ["rock.light", 2],
    ],
    body: [
      ["rock.mid", 5],
      ["stone.mid", 3],
    ],
    base: [
      ["stone.dark", 2],
      ["rock.dark", 2],
    ],
    under: "rock.dark",
    moss: {
      amount: 0.2,
      names: [
        ["stone.moss", 3],
        ["grass.dark", 1],
      ],
    },
  });

  // Gold flecks: a few 2 × 2 sparks on the copper seam's open front faces.
  let placed = 0;
  v.each((x, y, z, col) => {
    if (placed >= 4 || (col !== copper && col !== verdigris) || x & 1 || y & 1) return -1;
    const face = v.get(x, y, z + 1) === 0 ? 1 : v.get(x + 1, y, z) === 0 ? 2 : 0;
    if (!face || ctx.hash3(x, y, z, SEED + 6) > 0.25) return -1;
    placed++;
    if (face === 1) v.box(x, y, z, x + 1, y + 1, z, gold);
    else v.box(x, y, z, x, y + 1, z + 1, gold);
    return -1;
  });

  // Loose chunks at the foot: rock and a couple of ore lumps.
  const chunks: [number, number, number, string][] = [
    [-2, 12, 2, "ore.copper"],
    [12, -12, 2, "rock.dark"],
    [-15, 13, 1, "stone.dark"],
    [6, 14, 1, "ore.iron"],
  ];
  for (const [x, z, s, name] of chunks) v.box(x - s, -1, z - s, x + s - 1, s - 1, z + s - 1, c(name));
  // The copper lump wears its patina on top.
  v.box(-4, 1, 10, -3, 1, 11, verdigris);
  return { parts: [v.part("outcrop")] };
}

export default {
  assetId: "prop.ore_vein",
  version: 1,
  category: "prop",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Quarry ore outcrop: copper seam (verdigris), iron vein, gold flecks (resource node)." },
  build,
} satisfies AssetSource;
