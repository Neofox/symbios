// A basalt sea stack rising from the shallows by the cliffs: stacked strata,
// each a faceted (columnar) ring slightly offset from the one below, so the
// pillar steps out in ledges and widens toward the water. A flat grassy top
// holds two seabird nests; guano streaks run down the face below them.
// The wet foot is dark, crusted with barnacles and hung with seaweed.
// y = 0 is the asset pivot; the foot reaches y = -24 (1.5 m) to the sea floor.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";

const SEED = 4701;
const FOOT = -24;
const TOP = 124;
/** Wet band (dark rock, barnacles) and the seaweed line. */
const WET = 12;
const WEED = -2;

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-24, FOOT, -24], [23, TOP + 8, 23]);
  const r = ctx.rng(SEED);

  // Strata: [y0, y1) bands 8–14 voxels thick, each an octagonal ring (flat
  // faces on the axes and diagonals = basalt columns) with its own facet radii,
  // filled in 4 × 4 columns so the faces stay large and the ledges chunky.
  const strata: [number, number][] = [];
  for (let y = FOOT; y < TOP; ) {
    const t = 8 + Math.floor(r() * 4) * 2;
    strata.push([y, TOP - (y + t) < 6 ? TOP : y + t]);
    y = TOP - (y + t) < 6 ? TOP : y + t;
  }
  const FACETS = 8;
  strata.forEach(([y0, y1], k) => {
    const h = (y0 - FOOT) / (TOP - FOOT);
    // Wide foot, a waist, a slightly flared crown: basalt stacks are rarely straight.
    const R = 21.5 - 10.5 * h + Math.max(0, h - 0.75) * 10 + (r() - 0.5) * 2;
    const ox = Math.round((r() - 0.5) * 2) * 2;
    const oz = Math.round((r() - 0.5) * 2) * 2;
    const face: number[] = [];
    for (let i = 0; i < FACETS; i++) face.push(R * (0.86 + ctx.noise2(i * 0.9, k * 0.45, SEED) * 0.26));
    for (let z = -24; z < 24; z += 4)
      for (let x = -24; x < 24; x += 4) {
        const px = x + 2 - ox;
        const pz = z + 2 - oz;
        let inside = Math.hypot(px, pz) <= 23;
        for (let i = 0; i < FACETS && inside; i++) {
          const ac = (i / FACETS) * Math.PI * 2;
          if (px * Math.cos(ac) + pz * Math.sin(ac) > face[i]!) inside = false;
        }
        if (inside) v.box(x, y0, z, x + 3, y1 - 1, z + 3, k + 1);
      }
  });

  // Colour: each stratum one shade (light, mid, dark, deep cycle) with a few clusters;
  // ledge tops lighter, the wet foot dark. Placeholder indices are the stratum number + 1.
  const shades: [string, number][][] = [
    [["rock.mid", 7], ["rock.dark", 1]],
    [["rock.dark", 7], ["rock.mid", 1]],
    [["rock.mid", 6], ["rock.light", 1]],
    [["rock.dark", 6], ["rock.deep", 1]],
  ];
  const paints = shades.map((s, i) => pick(ctx, s, SEED + 10 + i, 4));
  const wet = pick(ctx, [["rock.deep", 4], ["rock.dark", 1]], SEED + 20, 4);
  const ledge = pick(ctx, [["rock.light", 5], ["stone.light", 1]], SEED + 21, 4);
  const barn = c("barnacle");
  const weed = c("seaweed");
  v.each((x, y, z, col) => {
    const k = col - 1;
    const up = v.get(x, y + 1, z) === 0;
    if (y < WET) {
      const line = WET - 4 + Math.round(ctx.noise2(x / 6, z / 6, SEED + 22) * 8);
      if (y < line) {
        if (y < WEED && ctx.noise2(x / 6 + y / 12, z / 6, SEED + 23) > 0.55) return weed;
        // Barnacle crust in 2-voxel clumps, thickest just below the waterline.
        const crust = 0.36 - Math.abs(y + 2) * 0.04;
        if (crust > 0 && ctx.hash3(x >> 1, y >> 1, z >> 1, SEED + 24) < crust) return barn;
        return wet(x, y, z);
      }
    }
    if (up) return ledge(x, y, z);
    return paints[k % paints.length]!(x, y, z);
  });

  // Seaweed strands hanging off the wet foot.
  for (let i = 0; i < 26; i++) {
    const a = r() * Math.PI * 2;
    const y0 = WEED - 2 - Math.floor(r() * 12);
    let x = Math.round(Math.cos(a) * 24);
    let z = Math.round(Math.sin(a) * 24);
    // Walk inward to the surface.
    for (let s = 0; s < 30 && v.get(x, y0, z) === 0; s++) {
      x -= Math.sign(x) * (Math.abs(x) >= Math.abs(z) ? 1 : 0);
      z -= Math.sign(z) * (Math.abs(z) > Math.abs(x) ? 1 : 0);
    }
    if (v.get(x, y0, z) === 0) continue;
    // One voxel proud along the dominant axis, so the strand touches the rock face.
    const alongX = Math.abs(Math.cos(a)) >= Math.abs(Math.sin(a));
    const nx = x + (alongX ? Math.sign(Math.cos(a)) : 0);
    const nz = z + (alongX ? 0 : Math.sign(Math.sin(a)));
    const len = 4 + Math.floor(r() * 6);
    v.box(nx, y0 - len, nz, nx, y0, nz, weed);
  }

  // The grassy cap: the top four voxels, with a lip that drips over the edge.
  const grass = pick(ctx, [["grass.mid", 4], ["grass.light", 2], ["grass.dark", 2]], SEED + 30, 3);
  const lip = c("grass.lip");
  v.each((x, y, z) => {
    if (y < TOP - 4) return -1;
    return grass(x, y, z);
  });
  v.each((x, y, z) => {
    if (y >= TOP - 4 || y < TOP - 9) return -1;
    const side = v.get(x + 1, y, z) === 0 || v.get(x - 1, y, z) === 0 || v.get(x, y, z + 1) === 0 || v.get(x, y, z - 1) === 0;
    if (!side) return -1;
    const drip = TOP - 5 - Math.floor(ctx.hash3(x >> 1, 0, z >> 1, SEED + 31) * 5);
    return y >= drip ? lip : -1;
  });

  // Nests near the seaward edge, with guano streaks running down below them.
  const cream = c("trim.cream");
  const pale = c("sand.light");
  const nests: [number, number][] = [
    [-4, 6],
    [6, -3],
  ];
  for (const [nx, nz] of nests) {
    // A round straw bowl: 2-voxel walls, a dark floor, two eggs, a few loose twigs.
    v.box(nx - 4, TOP, nz - 4, nx + 4, TOP + 2, nz + 4, (x, y, z) => {
      const dx = Math.abs(x - nx);
      const dz = Math.abs(z - nz);
      if (dx + dz > 6) return -1;
      const wall = dx + dz >= 4 || dx === 4 || dz === 4;
      if (!wall) return y === TOP ? c("straw.dark") : -1;
      if (y === TOP + 2 && dx + dz < 5) return -1;
      return c(ctx.hash3(x >> 1, y, z >> 1, SEED + 32) < 0.35 ? "straw.dark" : "straw.mid");
    });
    v.box(nx, TOP + 1, nz, nx, TOP + 1, nz, cream);
    v.box(nx - 1, TOP + 1, nz + 1, nx - 1, TOP + 1, nz + 1, cream);
    v.box(nx + 4, TOP + 2, nz - 1, nx + 5, TOP + 2, nz - 1, c("straw.dark"));
    v.box(nx - 2, TOP + 3, nz + 3, nx - 2, TOP + 3, nz + 5, c("straw.mid"));

    // Guano streaks: from the cap edge nearest the nest straight down the face,
    // three voxels wide and two deep, cream near the top fading to pale sand.
    const a = Math.atan2(nz, nx);
    const alongX = Math.abs(Math.cos(a)) >= Math.abs(Math.sin(a));
    const sgn = Math.sign(alongX ? Math.cos(a) : Math.sin(a));
    const base = alongX ? nz : nx;
    for (const [off, len] of [
      [-3, 30],
      [0, 52],
      [3, 22],
    ] as [number, number][]) {
      for (let y = TOP - 5; y > TOP - 5 - len; y--) {
        const fade = y < TOP - 5 - len * 0.55 ? pale : cream;
        for (let w = -1; w <= 1; w++) {
          if (Math.abs(w) === 1 && y < TOP - 5 - len * 0.8) continue;
          const lane = base + off + w;
          // March in from the outside to the first solid voxel.
          for (let d = 24; d > 0; d--) {
            const x = alongX ? sgn * d : lane;
            const z = alongX ? lane : sgn * d;
            if (v.get(x, y, z) === 0) continue;
            v.set(x, y, z, fade);
            v.set(alongX ? x - sgn : x, y, alongX ? z : z - sgn, fade);
            break;
          }
        }
      }
    }
  }
  return { parts: [v.part("stack")] };
}

export default {
  assetId: "prop.sea_stack",
  version: 1,
  category: "prop",
  footprint: { width: 3, depth: 3 },
  blocksNavigation: true,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Basalt sea stack (coast POI). Foot reaches 1.5 m below the pivot to the sea floor; wet band, barnacles and seaweed below about y = +0.75 m.",
  },
  build,
} satisfies AssetSource;
