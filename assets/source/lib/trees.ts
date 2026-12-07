// Forest silhouettes are built in broad blocks; the finer grid is reserved for props and creatures.
import type { BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { clumps, groovedBark, hideInside } from "./biomes.ts";
import { Vol, type V3 } from "./kit.ts";

/** A wind-bent pine. Three offset skirts overlap a square trunk, leaving ledges of dark needles. */
export function pine(ctx: BuildContext, seed: number, scale: number): BuildResult {
  const height = Math.round(84 * scale);
  const base = Math.round(14 * scale);
  const trunk = new Vol(ctx, [-5, -3, -5], [5, height, 5]);
  const bark = groovedBark(ctx, seed, 4);
  const half = Math.round(4 * scale);
  trunk.box(-half, -3, -half, half - 1, base + Math.round(15 * scale), half - 1, bark);
  const crown = new Vol(ctx, [-28, base, -28], [27, height - 1, 27]);
  const lean = ctx.hash3(0, 0, 0, seed) < 0.5 ? -1 : 1;
  const inside = (x: number, y: number, z: number) => {
    let distance = Infinity;
    for (let tier = 0; tier < 3; tier++) {
      const rise = (y / scale - 14 - tier * 18) / (tier === 2 ? 34 : 28);
      if (rise < 0 || rise > 1) continue;
      const width = (22 - tier * 5) * scale * (1 - 0.52 * rise);
      const dx = Math.abs(x - lean * tier * 2 * scale);
      const dz = Math.abs(z + tier * scale);
      distance = Math.min(distance, Math.max(dx, dz, (dx + dz) / 1.65) / width);
    }
    return distance;
  };
  clumps(ctx, crown, Math.round(7 * scale), inside, {
    top: ["pine.mid", "pine.light"], mid: ["pine.dark", "pine.mid"], under: ["pine.dark"],
  }, seed, 0.25, 0);
  return { parts: [trunk.part("trunk"), crown.part("needles", { sway: { fromY: 0, ramp: height - base } })] };
}

/** Three unequal crowns around a forked trunk, with broad flat sides and stepped shoulders. */
export function broadleaf(ctx: BuildContext, seed: number, scale: number): BuildResult {
  const wood = new Vol(ctx, [-16, -3, -14], [16, Math.ceil(50 * scale), 14]);
  const bark = groovedBark(ctx, seed, 4);
  const half = Math.round(5 * scale);
  wood.box(-half, -3, -half, half - 1, Math.round(39 * scale), half - 1, bark);
  const lean = ctx.hash3(0, 1, 0, seed) < 0.5 ? -1 : 1;
  const lobes: [V3, V3][] = [
    [[2, 49, -1], [17, 17, 16]],
    [[-14, 38, 5], [13, 12, 12]],
    [[13, 42, -8], [12, 11, 12]],
  ];
  for (const [[x, y, z]] of lobes) {
    wood.line([0, 22 * scale, 0], [x * scale * lean, y * scale, z * scale], 3 * scale, bark);
  }
  const canopy = new Vol(ctx, [-32, Math.floor(23 * scale), -28], [31, Math.ceil(67 * scale), 27]);
  const inside = (x: number, y: number, z: number) => {
    let distance = Infinity;
    for (const [[cx, cy, cz], [rx, ry, rz]] of lobes) {
      const dx = (x * lean / scale - cx) / rx;
      const dy = (y / scale - cy) / ry;
      const dz = (z / scale - cz) / rz;
      distance = Math.min(distance, dx ** 4 + dy ** 4 + dz ** 4);
    }
    return distance;
  };
  clumps(ctx, canopy, Math.round(7 * scale), inside, {
    top: ["oak.mid", "oak.light"], mid: ["oak.dark", "oak.mid"], under: ["oak.dark"],
  }, seed, 0.25, 0);
  hideInside(wood, canopy);
  return { parts: [wood.part("trunk"), canopy.part("canopy", { sway: { fromY: 0, ramp: 44 * scale } })] };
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
  clumps(ctx, v, 3, inside, { top: ["bush.light", "oak.light", "bush.mid"], mid: ["bush.mid", "bush.dark", "bush.light"], under: ["bush.dark"] }, seed);
  return { parts: [v.part("shrub", { sway: { fromY: 2, ramp: 14 } })] };
}

/** A mossy boulder cluster. */
export function boulder(ctx: BuildContext, seed: number, s: number): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-16, -2, -16], [16, 18, 16]);
  const r = ctx.rng(seed);
  // Three fractured blocks. Each has a broad face, a cut corner and a moss cap.
  const stone = (cx: number, cy: number, cz: number, rx: number, ry: number, rz: number) => {
    for (let y = -2; y <= Math.ceil(cy + ry); y++) {
      for (let z = Math.floor(cz - rz); z < cz + rz; z++) {
        for (let x = Math.floor(cx - rx); x < cx + rx; x++) {
          const dx = (x + 0.5 - cx) / rx;
          const dy = (y + 0.5 - cy) / ry;
          const dz = (z + 0.5 - cz) / rz;
          if (Math.max(Math.abs(dx), Math.abs(dy), Math.abs(dz)) > 1 || dx + dz > 1.35 || dy - dx > 1.44 || dy + dz > 1.55) continue;
          const moss = dy > 0.62 && dx - dz < -0.2;
          v.set(x, y, z, c(moss ? "stone.moss" : dy < -0.35 ? "stone.dark" : dy > 0.65 ? "stone.light" : "stone.mid"));
        }
      }
    }
  };
  stone(0, 4 * s, 0, 9 * s, 7 * s, 8 * s);
  stone((r() - 0.5) * 10 * s, 2 * s, 8 * s, 5 * s, 4 * s, 4 * s);
  stone(9 * s, s, (r() - 0.5) * 9 * s, 4 * s, 3 * s, 4 * s);
  return { parts: [v.part("rock")] };
}
