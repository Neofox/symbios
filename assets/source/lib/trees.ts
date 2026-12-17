// Forest silhouettes are built in broad blocks; the finer grid is reserved for props and creatures.
import type { BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { bareCrown, buriedWood, clumps, hideInside, type Lobe } from "./biomes.ts";
import { Vol, type V3 } from "./kit.ts";

/** One landscape-block course, with just the corner blocks cut off. */
function crownCourse(v: Vol, block: number, cx: number, cz: number, radiusX: number, radiusZ: number,
  bottom: number, top: number, color: number): void {
  for (let z = -radiusZ; z <= radiusZ; z++) {
    const trim = Math.abs(z) === radiusZ ? 1 : 0;
    const left = (cx - radiusX + trim) * block;
    const right = (cx + radiusX + 1 - trim) * block - 1;
    v.box(left, bottom * block, (cz + z) * block, right, (top + 1) * block - 1, (cz + z + 1) * block - 1, color);
  }
}

/** Three whorls separated by visible stretches of trunk. Each has a dark skirt and a smaller top. */
export function pine(ctx: BuildContext, seed: number, scale: number): BuildResult {
  const b = Math.round(8 * scale);
  const lean = ctx.hash3(0, 0, 0, seed) < 0.5 ? -1 : 1;
  const wood = new Vol(ctx, [-b, -3, -b], [b - 1, 19 * b, b - 1]);
  wood.box(-b, -3, -b, b - 1, b, b - 1, ctx.c("bark.dark"));
  const stem = Math.round(b * .7);
  wood.box(-stem, b, -stem, stem - 1, 18 * b, stem - 1, ctx.c("bark.mid"));
  const crown = new Vol(ctx, [-5*b, 4*b, -5*b], [6*b-1, 20*b-1, 6*b-1]);
  const shade = ctx.c("pine.dark"), needle = ctx.c("pine.mid"), tip = ctx.c("pine.light");
  crownCourse(crown, b, 0, -1, 3, 3, 4, 4, shade);
  crownCourse(crown, b, 0, 0, 4, 3, 5, 7, needle);
  crownCourse(crown, b, 0, 0, 3, 2, 8, 9, tip);
  crownCourse(crown, b, lean, 0, 2, 2, 11, 11, shade);
  crownCourse(crown, b, lean, 0, 3, 2, 12, 13, needle);
  crownCourse(crown, b, lean, 0, 2, 1, 14, 15, tip);
  crownCourse(crown, b, 0, 0, 2, 1, 17, 18, needle);
  crown.box(-b, 19*b, -b, b-1, 20*b-1, b-1, tip);
  hideInside(wood, crown);
  return { parts: [wood.part("trunk"), crown.part("needles", { sway: { fromY: 0, ramp: 16*b } })] };
}

/**
 * A stocky oak with a squared root collar and three overlapping shoulders cut on the forest grid.
 * `bare` builds the leafless tree: the trunk and a `branches` part, with no canopy.
 */
export function broadleaf(ctx: BuildContext, seed: number, scale: number, bare = false): BuildResult {
  const b = Math.round(8 * scale);
  const lean = ctx.hash3(0, 1, 0, seed) < 0.5 ? -1 : 1;
  const wood = new Vol(ctx, [-3*b, -3, -3*b], [3*b-1, 11*b, 3*b-1]);
  const foot = Math.min(scale > 1 ? 16 : 8, Math.round(b * 1.5)), bark = ctx.c("bark.mid"), shadow = ctx.c("bark.dark");
  const trunk = Math.round(foot * .73);
  wood.box(-foot, -3, -trunk, foot - 1, b - 1, trunk - 1, bark);
  wood.box(-trunk, -2, -foot, trunk - 1, b - 1, foot - 1, bark);
  wood.box(-trunk, b, -trunk, trunk - 1, 8 * b, trunk - 1, bark);
  wood.box(-trunk, b, -trunk, -trunk + 2, 4 * b, -2, shadow);
  wood.box(-2 * b, 5 * b, -b, b, 8 * b, b - 1, bark);
  wood.box(-b, 7 * b, -b, 2 * b, 9 * b, b - 1, bark);

  const crown = new Vol(ctx, [-6 * b, 5 * b, -6 * b], [7 * b - 1, 16 * b - 1, 7 * b - 1]);
  const green = ctx.c("oak.mid"), under = ctx.c("oak.dark"), light = ctx.c("oak.light");
  crownCourse(crown, b, 0, 0, 3, 3, 6, 6, under);
  crownCourse(crown, b, 0, 0, 4, 4, 7, 8, under);
  crownCourse(crown, b, 0, 0, 5, 4, 9, 12, green);
  crownCourse(crown, b, 0, 0, 4, 4, 13, 13, green);
  crownCourse(crown, b, 0, 0, 4, 3, 14, 14, light);
  crownCourse(crown, b, 0, 0, 3, 3, 15, 15, light);
  // A lower bough and a folded shoulder break the outline at opposite corners.
  crownCourse(crown, b, -2 * lean, 2, 2, 2, 6, 7, under);
  crownCourse(crown, b, 3 * lean, -2, 2, 2, 10, 13, green);
  // Step the shade boundary by one block in a few wide patches along the lip.
  crown.box(-3 * b, 8 * b, 4 * b, -b - 1, 9 * b - 1, 5 * b - 1, green);
  crown.box(b, 8 * b, 4 * b, 3 * b - 1, 9 * b - 1, 5 * b - 1, green);
  crown.box(4 * b, 8 * b, -2 * b, 5 * b - 1, 9 * b - 1, b - 1, green);
  const branches = bare ? buriedWood(ctx, wood, crown) : undefined;
  hideInside(wood, crown);
  if (branches) {
    // The crown's frame: boughs from the top of the trunk into each shoulder, and twigs fanned from their tips.
    const limbs: Lobe[] = [[[-4 * b, 12 * b, -b], [3 * b, 2 * b, 2 * b]], [[4 * b, 13 * b, 2 * b], [3 * b, 2 * b, 2 * b]],
      [[-b, 13 * b, 4 * b], [3 * b, 2 * b, 3 * b]], [[b, 14 * b, -4 * b], [3 * b, 2 * b, 3 * b]], [[0, 14 * b, 0], [4 * b, 2 * b, 4 * b]]];
    bareCrown(ctx, branches, limbs, bark, seed + 12, Math.max(1.6, b * 0.3), 2);
    return { parts: [wood.part("trunk"), branches.part("branches", {}, [0, 0, 0])] };
  }
  return { parts: [wood.part("trunk"), crown.part("canopy", { sway: { fromY: 0, ramp: 11*b } })] };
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

/** A split fieldstone. The shelf and the missing corner reveal its bedding planes. */
export function boulder(ctx: BuildContext, seed: number, s: number): BuildResult {
  const v = new Vol(ctx, [-16, -2, -16], [16, 18, 16]);
  const side = ctx.hash3(0, 0, 0, seed) < .5 ? -1 : 1;
  const slab = (x0: number, y0: number, z0: number, x1: number, y1: number, z1: number, role: string) =>
    v.box(Math.round(side*x0*s), Math.round(y0*s), Math.round(z0*s),
      Math.round(side*x1*s), Math.round(y1*s), Math.round(z1*s), ctx.c(role));
  slab(-10, -2, -8, 9, 1, 8, "fieldstone.shadow");
  slab(-10, 2, -8, 7, 10, 7, "fieldstone.face");
  slab(-8, 10, -8, 7, 12, 5, "fieldstone.face");
  slab(-8, 12, -7, 5, 13, 4, "fieldstone.edge");
  slab(8, 2, -7, 10, 8, 4, "fieldstone.edge");
  slab(6, 0, 6, 11, 5, 9, "fieldstone.shadow");
  return { parts: [v.part("rock")] };
}
