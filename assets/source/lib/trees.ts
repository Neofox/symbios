// Forest silhouettes are built in broad blocks; the finer grid is reserved for props and creatures.
import type { BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { clumps, hideInside } from "./biomes.ts";
import { Vol, type V3 } from "./kit.ts";

/** A narrow spruce with a continuous crown and a stepped leader, on a coarse forest grid. */
export function pine(ctx: BuildContext, seed: number, scale: number): BuildResult {
  const block = Math.round(8 * scale);
  const wood = new Vol(ctx, [-block, -3, -block], [block - 1, block * 9, block - 1]);
  const bark = ctx.c("bark.mid");
  wood.box(-block, -3, -block, block - 1, block * 6, block - 1, bark);
  wood.box(-block + 1, block * 6, -block + 1, block - 2, block * 9, block - 2, bark);
  const crown = new Vol(ctx, [-5 * block, 5 * block, -5 * block], [5 * block - 1, 20 * block - 1, 5 * block - 1]);
  const bend = ctx.hash3(0, 0, 0, seed) < 0.5 ? -1 : 1;
  // Distances are in landscape blocks. The bevel clips just the corners of each tier.
  const inside = (x: number, y: number, z: number) => {
    const row = Math.floor(y / block);
    // A tall, slightly leaning crown with a heavy lower bough on one side.
    const radius = row < 7 ? 3.1 : row < 12 ? 4.15 : row < 16 ? 3.6 : row < 19 ? 2.6 : 1.6;
    const offset = row < 10 ? -0.5 : row < 16 ? 0 : 0.5;
    const dx = Math.abs(x / block - bend * offset);
    const dz = Math.abs(z / block) * 1.09;
    return Math.max(dx, dz, (dx + dz) / 1.65) / radius;
  };
  clumps(ctx, crown, block, inside, {
    top: ["pine.mid", "pine.light"], mid: ["pine.mid"], under: ["pine.dark"],
  }, seed, 0.22, 0);
  return { parts: [wood.part("trunk"), crown.part("needles", { sway: { fromY: 0, ramp: 15 * block } })] };
}

/** Tall, blunt oak. The trunk and crown use half-metre blocks on the mature tree. */
export function broadleaf(ctx: BuildContext, seed: number, scale: number): BuildResult {
  const block = Math.round(8 * scale);
  const halfTrunk = Math.min(8, block);
  const wood = new Vol(ctx, [-3 * block, -3, -3 * block], [3 * block - 1, 10 * block, 3 * block - 1]);
  const bark = ctx.c("bark.mid");
  const dark = ctx.c("bark.dark");
  wood.box(-halfTrunk, -3, -halfTrunk, halfTrunk - 1, 8 * block, halfTrunk - 1, bark);
  wood.box(-halfTrunk, -3, -halfTrunk, -halfTrunk + 2, 6 * block, 0, dark);
  const lean = ctx.hash3(0, 1, 0, seed) < 0.5 ? -1 : 1;
  wood.box(block * lean, 6 * block, -block, 2 * block * lean, 9 * block - 1, block - 1, bark);
  const canopy = new Vol(ctx, [-6 * block, 6 * block, -6 * block], [6 * block - 1, 16 * block - 1, 6 * block - 1]);
  // One tall central crown and two lower shoulders. A bevel along each edge
  // lets the light describe a solid mass all the way out to the island camera.
  const lobes: [V3, V3][] = [
    [[0, 11.5, 0], [3.9, 4.6, 3.7]],
    [[-2.5, 10.1, 0.9], [2.6, 3.4, 3.2]],
    [[2.6, 9.5, -1.3], [2.4, 3.5, 2.8]],
  ];
  const inside = (x: number, y: number, z: number) => {
    let distance = Infinity;
    for (const [[cx, cy, cz], [rx, ry, rz]] of lobes) {
      const dx = Math.abs(x * lean / block - cx) / rx;
      const dy = Math.abs(y / block - cy) / ry;
      const dz = Math.abs(z / block - cz) / rz;
      const bevel = Math.max(dx + dy, dy + dz, dz + dx) / 1.65;
      distance = Math.min(distance, Math.max(dx, dy, dz, bevel));
    }
    return distance;
  };
  clumps(ctx, canopy, block, inside, {
    top: ["oak.mid", "oak.light"], mid: ["oak.mid"], under: ["oak.dark"],
  }, seed, 0.2, 0);
  hideInside(wood, canopy);
  return { parts: [wood.part("trunk"), canopy.part("canopy", { sway: { fromY: 0, ramp: 10 * block } })] };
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
