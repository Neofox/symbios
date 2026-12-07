// Builders shared by the small scatter assets (deco.*). Each fits a 4 x 4
// voxel tile (1/4 m) around its pivot so instanced scatter never overlaps.
import type { BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "./kit.ts";

export function tuft(ctx: BuildContext, seed: number, tall: boolean): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-2, 0, -2], [1, 8, 1]);
  const blades = tall ? 7 : 5;
  for (let i = 0; i < blades; i++) {
    const x = Math.floor(ctx.hash3(i, 0, 0, seed) * 4) - 2;
    const z = Math.floor(ctx.hash3(i, 1, 0, seed) * 4) - 2;
    const hgt = (tall ? 4 : 2) + Math.floor(ctx.hash3(i, 2, 0, seed) * (tall ? 4 : 2));
    const col = ["tuft.dark", "tuft.mid", "tuft.light"][Math.floor(ctx.hash3(i, 3, 0, seed) * 3)]!;
    for (let y = 0; y < hgt; y++) v.set(x, y, z, c(y === hgt - 1 && hgt > 3 ? "tuft.light" : col));
  }
  return { parts: [v.part("tuft", { sway: { fromY: 0, ramp: tall ? 7 : 4 } })] };
}

export function flower(ctx: BuildContext, color: string, seed: number): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-2, 0, -2], [1, 7, 1]);
  const heads: [number, number, number][] = [
    [0, 4 + Math.floor(ctx.hash3(0, 0, 0, seed) * 2), 0],
    [-2, 2 + Math.floor(ctx.hash3(1, 0, 0, seed) * 2), 1],
  ];
  for (const [x, top, z] of heads) {
    for (let y = 0; y < top; y++) v.set(x, y, z, c("tuft.dark"));
    v.set(x, top, z, c("flower.center"));
    for (const [dx, dz] of [
      [1, 0],
      [-1, 0],
      [0, 1],
      [0, -1],
    ] as [number, number][])
      v.set(x + dx, top, z + dz, c(color));
    v.set(x, top + 1, z, c(color));
  }
  v.set(-1, 1, -1, c("tuft.mid"));
  v.set(1, 1, -2, c("tuft.light"));
  return { parts: [v.part("flower", { sway: { fromY: 0, ramp: 6 } })] };
}
