// A cave entrance set against the foot of a cliff: a rugged, terraced rock
// facade with two buttresses and a heavy lintel around a dark arched opening
// that recedes into blackness. Roots hang from the lintel, moss drapes the
// ledges and rubble litters the threshold. The back (-Z) is flat so it sits
// flush against the cliff wall.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { type V3, Vol } from "../lib/kit.ts";
import { cbox, fillSdf, rough, shadeRock, union } from "../lib/resources.ts";

const SEED = 4401;
/** Front of the opening (z) and how far back the tunnel goes. */
const FRONT = 15;
const BACK = -11;

/** Half width of the arch at height y and depth z (narrows with depth, like a throat). */
function archHalfWidth(y: number, z: number): number {
  const depth = (FRONT - z) / (FRONT - BACK);
  const s = 1 - 0.3 * depth;
  const w = 11 * s;
  const spring = 19 * s;
  const rise = 14 * s;
  // The throat floor stays two voxels above the pivot so it never sits coplanar with the terrain.
  if (y < 2) return -1;
  if (y < spring) return w;
  const t = (y - spring) / rise;
  return t >= 1 ? -1 : w * Math.sqrt(1 - t * t);
}

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-40, -4, -16], [39, 67, 15]);
  const ROCK = c("rock.mid");
  // Every block runs past z = -16 so the clip leaves the back flat.
  const mass = rough(
    ctx,
    union(
      cbox([-36, -6, -24], [35, 50, 4], 8, 8, 10),
      cbox([-30, -6, -24], [-12, 42, 12], 4, 6, 4),
      cbox([12, -6, -24], [31, 38, 11], 4, 6, 4),
      cbox([-17, 28, -24], [17, 46, 10], 4, 6, 4),
      cbox([-26, 40, -24], [8, 62, -1], 6, 8, 6),
      cbox([2, 40, -24], [30, 56, -3], 6, 6, 6),
      cbox([-40, -6, -24], [-26, 22, 5], 4, 6, 4),
      cbox([26, -6, -24], [39, 18, 3], 4, 6, 4),
      // Proud chunks that break up the big faces.
      cbox([-28, -6, 6], [-18, 14, 15], 4, 4, 4),
      cbox([18, 8, 6], [28, 20, 14], 2, 4, 2),
      cbox([-36, 26, 0], [-28, 34, 8], 2, 2, 2),
      cbox([22, 34, -4], [32, 44, 6], 2, 4, 2),
    ),
    2,
    12,
    SEED,
  );
  fillSdf(ctx, v, (x, y, z) => (y < -3 ? 1 : mass(x, y, z)), 4, ROCK, 0, SEED);

  // Carve the arched tunnel; remember the hollow for the lining pass.
  const hollow = (x: number, y: number, z: number) => z >= BACK && Math.abs(x + 0.5) <= archHalfWidth(y, z);
  v.each((x, y, z) => (hollow(x, y, z) ? 0 : -1));

  shadeRock(ctx, v, {
    seed: SEED,
    only: ROCK,
    ground: -3,
    baseBand: 7,
    top: [
      ["rock.light", 3],
      ["stone.light", 1],
    ],
    // Horizontal strata: bands a few voxels tall, each mostly one shade.
    strata: (y) => {
      const b = Math.floor((y + 40) / 6) % 4;
      return b === 0 ? [["rock.dark", 4], ["rock.mid", 1]] : b === 2 ? [["rock.mid", 4], ["rock.light", 1]] : [["rock.mid", 5], ["rock.dark", 1]];
    },
    base: [
      ["rock.dark", 3],
      ["rock.deep", 1],
    ],
    moss: {
      amount: 0.42,
      names: [
        ["stone.moss", 3],
        ["forest.moss", 2],
        ["grass.dark", 1],
      ],
    },
  });

  // Line the throat: four voxels deep, darkening with depth so it reads as blackness.
  const deep = c("cave.deep");
  const dark = c("cave.dark");
  const rim = c("rock.deep");
  const near = (x: number, y: number, z: number) => {
    for (let k = 0; k <= 4; k++)
      if (hollow(x + k, y, z) || hollow(x - k, y, z) || hollow(x, y - k, z) || hollow(x, y + k, z) || hollow(x, y, z - k) || hollow(x, y, z + k)) return true;
    return false;
  };
  v.each((x, y, z) => {
    if (z < BACK - 4 || !near(x, y, z)) return -1;
    if (z <= 1) return deep;
    if (z <= 9) return dark;
    return rim;
  });

  // The back sits against the cliff: one flat colour (cheap, never seen).
  v.each((x, y, z) => (z === -16 && v.get(x, y, z + 1) !== 0 ? c("rock.dark") : -1));

  // The floor of the throat: dark earth fading into the cave.
  v.box(-10, -3, BACK, 9, 1, FRONT, (x, y, z) => (v.get(x, y, z) === 0 ? -1 : z < 4 ? deep : z < 10 ? dark : c("dirt.deep")));

  // Hanging roots from the lintel soffit, just inside the arch.
  const roots: [number, number, number, number][] = [
    [-8, 12, 7, 0],
    [-5, 13, 11, 1],
    [-2, 11, 5, 0],
    [1, 13, 13, 1],
    [4, 12, 8, 0],
    [7, 11, 6, 1],
    [-6, 9, 9, 0],
    [3, 9, 10, 1],
  ];
  // Each root hangs from the first solid voxel above the hollow floor.
  const soffit = (x: number, z: number) => {
    for (let y = 0; y < 48; y++) if (v.get(x, y, z) === 0 && v.get(x, y + 1, z) !== 0) return y;
    return -1;
  };
  for (const [x, z, len, kink] of roots) {
    const top = soffit(x, z);
    if (top < 0) continue;
    for (let i = 0; i < len; i++) {
      const kx = kink && i > len / 2 ? 1 : 0;
      v.set(x + kx, top - i, z, c(i < 2 ? "bark.dark" : i % 5 === 4 ? "bark.light" : "bark.mid"));
    }
  }

  // Moss curtain over the arch's front lip.
  for (let x = -12; x <= 11; x++) {
    const top = soffit(x, FRONT - 2);
    if (top < 0) continue;
    const drop = Math.floor(ctx.hash3(x >> 1, 0, 0, SEED + 8) * 4);
    for (let i = 0; i < drop; i++) v.box(x, top - i, FRONT - 3, x, top - i, FRONT - 2, c(i === drop - 1 ? "forest.moss" : "stone.moss"));
  }

  // Rubble at the threshold.
  const rubble: [V3, number, string][] = [
    [[-14, 0, 13], 3, "rock.dark"],
    [[-11, 0, 9], 2, "rock.mid"],
    [[13, 0, 13], 2, "rock.mid"],
    [[16, 0, 9], 3, "rock.dark"],
    [[6, 0, 12], 2, "rock.light"],
    [[-4, 2, 6], 2, "rock.dark"],
  ];
  for (const [[x, y, z], s, name] of rubble) {
    v.box(x - s, y - 1, z - s, x + s - 1, y + s - 1, z + s - 1, c(name));
    v.box(x - s + 1, y + s, z - s + 1, x + s - 2, y + s, z + s - 2, c(name === "rock.light" ? "rock.light" : "rock.mid"));
  }
  return { parts: [v.part("cave")] };
}

export default {
  assetId: "prop.cave_mouth",
  version: 1,
  category: "prop",
  footprint: { width: 10, depth: 4 },
  blocksNavigation: true,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Cave entrance facade for the cliff base (POI: cave mouth); flat back sits flush against the cliff.",
  },
  build,
} satisfies AssetSource;
