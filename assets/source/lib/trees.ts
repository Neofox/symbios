// Tree, bush and boulder builders shared by the forest assets. Foliage uses
// 3-voxel macro cells so canopies read as chunky handcrafted clumps.
import type { BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { foliage, pick, Vol, type V3 } from "./kit.ts";

function bark(ctx: BuildContext, seed: number) {
  const c = ctx.c;
  return (x: number, y: number, z: number) => {
    const a = Math.atan2(z + 0.5, x + 0.5);
    if (Math.floor((a / Math.PI) * 6 + y * 0.08 + 6) % 3 === 0) return c("bark.dark");
    return c(ctx.hash3(x, y >> 2, z, seed) < 0.25 ? "bark.light" : "bark.mid");
  };
}

/** A tiered pine: stacked drooping skirts of needles around a straight trunk. */
export function pine(ctx: BuildContext, seed: number, s: number): BuildResult {
  const c = ctx.c;
  const height = Math.round(84 * s);
  const R = 22 * s;
  const trunk = new Vol(ctx, [-4, -3, -4], [3, height, 3]);
  trunk.cyl(0, 0, (y) => (y < 2 ? 3.6 : 2.6), -3, Math.round(height * 0.8), bark(ctx, seed));
  const leaves = new Vol(ctx, [-30, 0, -30], [30, height + 8, 30]);
  const tiers = 5;
  const base = Math.round(14 * s);
  const span = height - base;
  const inside = (x: number, y: number, z: number) => {
    let best = Infinity;
    for (let i = 0; i < tiers; i++) {
      const y0 = base + (span * i) / tiers - 2 * s;
      const thick = (span / tiers) * 1.35;
      if (y < y0 || y > y0 + thick) continue;
      const t = (y - y0) / thick;
      const r = R * (1 - i / (tiers + 0.6)) * (1 - t * 0.62) + 2;
      const wob = (ctx.noise2(Math.atan2(z, x) * 2 + i * 3, i, seed) - 0.5) * 0.3;
      best = Math.min(best, Math.hypot(x, z) / r + wob);
    }
    // Spire.
    if (y > height - 6 * s && Math.hypot(x, z) < 3) best = Math.min(best, 0.5);
    return best;
  };
  foliage(ctx, leaves, 3, inside, { top: ["pine.light", "pine.mid", "pine.light"], mid: ["pine.mid", "pine.mid", "pine.dark", "pine.light"], under: ["pine.dark", "pine.dark", "bark.dark"] }, seed);
  return { parts: [trunk.part("trunk"), leaves.part("needles", { sway: { fromY: base, ramp: span } })] };
}

/** A rounded broadleaf tree with a few canopy lobes. */
export function broadleaf(ctx: BuildContext, seed: number, s: number): BuildResult {
  const c = ctx.c;
  const r = ctx.rng(seed);
  const trunkTop = Math.round(34 * s);
  const trunk = new Vol(ctx, [-10, -3, -10], [10, trunkTop + 12, 10]);
  const b = bark(ctx, seed);
  trunk.cyl(0, 0, (y) => (y < 2 ? 4.8 * s + 1 : 3.4 * s + 0.8), -3, trunkTop, b);
  const lobes: [V3, V3][] = [[[0, trunkTop + 14 * s, 0], [19 * s, 12 * s, 18 * s]]];
  for (let i = 0; i < 4; i++) {
    const a = (i / 4) * Math.PI * 2 + r() * 0.8;
    const d = (9 + r() * 5) * s;
    const c0: V3 = [Math.cos(a) * d, trunkTop + (8 + r() * 10) * s, Math.sin(a) * d];
    lobes.push([c0, [(11 + r() * 4) * s, (8 + r() * 3) * s, (11 + r() * 4) * s]]);
    trunk.line([0, trunkTop - 6 * s, 0], [c0[0] * 0.7, c0[1] - 4 * s, c0[2] * 0.7], 1.8 * s + 0.6, b);
  }
  const top = Math.ceil(trunkTop + 30 * s);
  const canopy = new Vol(ctx, [-36, Math.floor(trunkTop - 4), -36], [36, top, 36]);
  const inside = (x: number, y: number, z: number) => {
    let best = Infinity;
    for (const [[cx, cy, cz], [rx, ry, rz]] of lobes) best = Math.min(best, ((x - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 + ((z - cz) / rz) ** 2);
    return best - (ctx.noise2(x * 0.1 + y * 0.05, z * 0.1, seed) - 0.5) * 0.3;
  };
  foliage(ctx, canopy, 3, inside, { top: ["oak.light", "oak.sun", "oak.light"], mid: ["oak.mid", "oak.mid", "oak.light", "oak.dark"], under: ["oak.dark", "oak.dark", "oak.mid"] }, seed);
  void c;
  return { parts: [trunk.part("trunk"), canopy.part("canopy", { sway: { fromY: 0, ramp: top - trunkTop + 4 } }, [0, 0, 0])] };
}

/** A wild shrub without fruit. */
export function shrub(ctx: BuildContext, seed: number, s: number): BuildResult {
  const v = new Vol(ctx, [-14, 0, -14], [14, 18, 14]);
  const r = ctx.rng(seed);
  const blobs: [V3, V3][] = [[[0, 5 * s, 0], [10 * s, 6 * s, 9 * s]]];
  for (let i = 0; i < 3; i++) blobs.push([[(r() - 0.5) * 10 * s, (6 + r() * 4) * s, (r() - 0.5) * 10 * s], [6 * s, 5 * s, 6 * s]]);
  const inside = (x: number, y: number, z: number) => {
    let best = Infinity;
    for (const [[cx, cy, cz], [rx, ry, rz]] of blobs) best = Math.min(best, ((x - cx) / rx) ** 2 + ((y - cy) / ry) ** 2 + ((z - cz) / rz) ** 2);
    return y < 0 ? 9 : best;
  };
  foliage(ctx, v, 2, inside, { top: ["bush.light", "oak.light", "bush.mid"], mid: ["bush.mid", "bush.dark", "bush.light"], under: ["bush.dark"] }, seed);
  return { parts: [v.part("shrub", { sway: { fromY: 2, ramp: 14 } })] };
}

/** A mossy boulder cluster. */
export function boulder(ctx: BuildContext, seed: number, s: number): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, -2, -16], [16, 18, 16]);
  const r = ctx.rng(seed);
  const rock = pick(ctx, [["stone.mid", 5], ["stone.light", 3], ["stone.dark", 2]], seed, 3);
  v.ell(0, 3 * s, 0, 10 * s, 8 * s, 9 * s, rock);
  v.ell((r() - 0.5) * 12 * s, 1.5 * s, 8 * s, 5 * s, 4 * s, 5 * s, rock);
  v.ell(9 * s, 1 * s, (r() - 0.5) * 10 * s, 4 * s, 3 * s, 4 * s, rock);
  // Flatten into blocky facets: knock off a few corners, moss on the tops.
  v.each((x, y, z, col) => {
    if (ctx.hash3(x >> 2, y >> 2, z >> 2, seed + 1) < 0.08) return 0;
    if (v.get(x, y + 1, z) === 0 && ctx.noise2(x * 0.2, z * 0.2, seed) > 0.45) return c("stone.moss");
    return col === 0 ? -1 : -1;
  });
  return { parts: [v.part("rock")] };
}
