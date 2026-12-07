// A large old oak: flared roots, grooved bark, three thick limbs and a chunky
// clustered canopy built from 3-voxel macro cells (sunlit tops, shaded
// undersides). Twig piles at the foot show the material.twig resource
// (fill variants). ~5.7 m tall, ~4.6 m across.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { foliage, pick, Vol, type V3 } from "../lib/kit.ts";

const BLOBS: [V3, V3][] = [
  [[0, 66, 0], [30, 17, 27]],
  [[-21, 58, 8], [18, 13, 17]],
  [[19, 60, -6], [19, 14, 18]],
  [[3, 78, -3], [21, 12, 19]],
  [[-7, 56, -19], [16, 11, 14]],
  [[9, 55, 18], [16, 11, 14]],
  [[-14, 72, -8], [14, 10, 13]],
];

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  // ---- trunk, roots and limbs (no wind)
  const trunk = new Vol(ctx, [-14, -4, -14], [14, 70, 14]);
  const bark = (x: number, y: number, z: number) => {
    const a = Math.atan2(z + 0.5, x + 0.5);
    const groove = Math.floor((a / Math.PI) * 9 + y * 0.06 + 9);
    if (groove % 3 === 0) return c("bark.dark");
    if (z < -2 && y < 12 && ctx.noise2(x * 0.4, y * 0.3, 5) > 0.55) return c("stone.moss");
    return c(ctx.noise2(a * 3, y * 0.15, 6) > 0.62 ? "bark.light" : "bark.mid");
  };
  trunk.cyl(0, 0, (y) => (y < 0 ? 7.5 : y < 4 ? 7.5 - y * 0.4 : y < 30 ? 5.6 - y * 0.02 : 5), -4, 44, bark);
  // Root flares.
  for (const [dx, dz, len] of [
    [1, 0.2, 11],
    [-0.8, 0.7, 10],
    [-0.3, -1, 11],
    [0.6, -0.8, 9],
    [0.1, 1, 9],
  ] as [number, number, number][]) {
    const n = Math.hypot(dx, dz);
    trunk.line([0, 2, 0], [(dx / n) * len, -1, (dz / n) * len], (t) => 3.2 - t * 2.2, bark);
  }
  // Limbs into the canopy.
  for (const [to, r] of [
    [[-16, 56, 6], 3.4],
    [[15, 58, -5], 3.4],
    [[2, 66, -2], 3.8],
    [[-6, 54, -15], 2.6],
    [[7, 53, 14], 2.6],
  ] as [V3, number][])
    trunk.line([0, 40, 0], to, (t) => r - t * 1.2, bark);
  // Mushrooms at the foot.
  for (const [x, z] of [
    [6, 5],
    [-7, 3],
  ] as [number, number][]) {
    trunk.box(x, 0, z, x, 1, z, c("mushroom.stem"));
    trunk.box(x - 1, 2, z - 1, x + 1, 2, z + 1, c("mushroom.cap"));
    trunk.set(x, 2, z, c("mushroom.spot"));
  }

  // ---- canopy (sways)
  const canopy = new Vol(ctx, [-42, 36, -42], [42, 96, 42]);
  const inside = (x: number, y: number, z: number) => {
    let best = Infinity;
    for (const [[cx, cy, cz], [rx, ry, rz]] of BLOBS) {
      const d = ((x - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 + ((z - cz) / rz) ** 2;
      best = Math.min(best, d);
    }
    // Wobble the surface so blobs read as leaf clumps, not spheres.
    return best - (ctx.noise2(x * 0.09 + y * 0.05, z * 0.09, 17) - 0.5) * 0.35;
  };
  foliage(ctx, canopy, 3, inside, { top: ["oak.light", "oak.sun", "oak.light", "oak.sun"], mid: ["oak.mid", "oak.mid", "oak.light", "oak.dark"], under: ["oak.dark", "oak.dark", "oak.mid"] }, 23);
  // A few autumn-touched leaves for warmth.
  canopy.each((x, y, z, col) => (col !== 0 && ctx.hash3(x >> 2, y >> 2, z >> 2, 29) < 0.018 ? c("oak.autumn") : -1));

  // ---- twig piles (resource fill variants)
  const twigs = (seed: number, cx: number, cz: number) => {
    const v = new Vol(ctx, [cx - 6, 0, cz - 6], [cx + 6, 4, cz + 6]);
    const wood = pick(ctx, [["bark.light", 3], ["bark.mid", 2], ["plank.dark", 1]], seed);
    for (let i = 0; i < 7; i++) {
      const a = ctx.hash3(i, 0, 0, seed) * Math.PI;
      const len = 4 + ctx.hash3(i, 1, 0, seed) * 4;
      const y = i < 4 ? 0 : 1;
      const ox = (ctx.hash3(i, 2, 0, seed) - 0.5) * 4;
      const oz = (ctx.hash3(i, 3, 0, seed) - 0.5) * 4;
      for (let s = -len / 2; s <= len / 2; s += 0.5)
        v.set(Math.round(cx + ox + Math.cos(a) * s), y, Math.round(cz + oz + Math.sin(a) * s), wood);
    }
    return v;
  };
  return {
    parts: [
      trunk.part("trunk"),
      canopy.part("canopy", { sway: { fromY: 0, ramp: 60 } }, [0, 0, 0]),
      twigs(301, 13, 9).part("twigs_partial", { hints: { variant: { fill: "partial" } } }),
      twigs(302, -12, 12).part("twigs_full", { hints: { variant: { fill: "full" } } }),
    ],
  };
}

export default {
  assetId: "flora.oak_tree.large",
  version: 1,
  category: "flora",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build,
} satisfies AssetSource;
