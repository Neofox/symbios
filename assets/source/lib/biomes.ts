// Biome landmarks and dressing: the autumn birch wood, the maple stands, the
// orchard, the glowing mushroom glade and the wildflower meadow. Same rules as
// trees.ts and ruins.ts (original designs, made to read well from the game camera):
// - canopies are macro clumps (clumps(), a smoother-coloured foliage()),
//   sunlit tops and shaded undersides;
// - colour in clusters, details at 2–4 voxels;
// - trunks in constant-radius sections and limbs culled where the leaves hide
//   them (hideInside): tapered voxel cylinders and buried limbs cost far more
//   triangles than they show;
// - sway colours (leaves, fruit) only in canopy parts, never in trunk parts;
// - everything touching the ground stays inside the footprint; trunks are
//   buried 3 voxels so they sit on stepped terrain.
import type { BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol, type LPaint, type V3 } from "./kit.ts";

export type Lobe = [V3, V3];

/** Distance to the nearest box-shaped lobe, with clipped corners and a gently irregular edge. */
export function lobeField(ctx: BuildContext, lobes: Lobe[], seed: number, wobble = 0.3): (x: number, y: number, z: number) => number {
  return (x, y, z) => {
    let best = Infinity;
    for (const [[cx, cy, cz], [rx, ry, rz]] of lobes) {
      const dx = ((x - cx) / rx) ** 2;
      const dy = ((y - cy) / ry) ** 2;
      const dz = ((z - cz) / rz) ** 2;
      best = Math.min(best, Math.max(dx, dy, dz, (dx + dy + dz) / 1.75));
    }
    return best - (ctx.noise2(x * 0.1 + y * 0.05, z * 0.1, seed) - 0.5) * wobble;
  };
}

/**
 * foliage() from kit.ts with smoother colour: each macro cell takes its shade
 * from low-frequency noise only (no per-cell hash, no per-voxel rim flecks),
 * so shades form clusters several clumps wide. Same exposure rule: sunlit tops,
 * shaded undersides. Bigger same-colour areas also mesh to far fewer triangles.
 */
export function clumps(
  ctx: BuildContext,
  v: Vol,
  m: number,
  inside: (x: number, y: number, z: number) => number,
  colors: { top: string[]; mid: string[]; under: string[] },
  seed: number,
  freq = 0.3,
  ragged = 0.14,
): Set<string> {
  const [x0, y0, z0] = v.min;
  const [x1, y1, z1] = v.max;
  const filled = new Set<string>();
  const key = (a: number, b: number, c: number) => `${a},${b},${c}`;
  for (let mz = Math.floor(z0 / m); mz <= Math.floor(z1 / m); mz++)
    for (let my = Math.floor(y0 / m); my <= Math.floor(y1 / m); my++)
      for (let mx = Math.floor(x0 / m); mx <= Math.floor(x1 / m); mx++) {
        const d = inside((mx + 0.5) * m, (my + 0.5) * m, (mz + 0.5) * m);
        if (d > 1) continue;
        if (d > 0.82 && ctx.hash3(mx, my, mz, seed + 7) < ragged) continue;
        filled.add(key(mx, my, mz));
      }
  const top = colors.top.map((n) => ctx.c(n));
  const mid = colors.mid.map((n) => ctx.c(n));
  const under = colors.under.map((n) => ctx.c(n));
  for (const k of filled) {
    const [mx, my, mz] = k.split(",").map(Number) as V3;
    const up = !filled.has(key(mx, my + 1, mz));
    const down = !filled.has(key(mx, my - 1, mz));
    const set = up ? top : down ? under : mid;
    const n = ctx.noise2(mx * freq + my * freq * 0.6, mz * freq - my * freq * 0.4, seed);
    const col = set[Math.min(set.length - 1, Math.floor(n * set.length))]!;
    v.box(mx * m, my * m, mz * m, mx * m + m - 1, my * m + m - 1, mz * m + m - 1, col);
  }
  return filled;
}

/**
 * Grooved bark in the trees.ts colours: dark grooves that wander slowly up
 * the trunk, lighter bark in broad patches, optional moss on the north (-Z)
 * foot. Grooves stay near-vertical so the mesher can merge long runs.
 */
export function groovedBark(ctx: BuildContext, seed: number, grooves = 6, mossTo = 0): (x: number, y: number, z: number) => number {
  const c = ctx.c;
  const dark = c("bark.dark");
  const light = c("bark.light");
  const mid = c("bark.mid");
  const moss = c("stone.moss");
  return (x, y, z) => {
    const a = Math.atan2(z + 0.5, x + 0.5);
    const drift = (ctx.noise2(y * 0.05, 0.5, seed) - 0.5) * 1.6;
    if (Math.floor((a / Math.PI) * grooves + grooves + drift) % 3 === 0) return dark;
    if (z < -2 && y < mossTo && ctx.noise2(x * 0.3, y * 0.2, seed + 9) > 0.5) return moss;
    return ctx.noise2(a * 2.5 + 7, y * 0.1, seed + 3) > 0.66 ? light : mid;
  };
}

/**
 * Clears wood buried deep inside the canopy: those voxels are never seen, yet
 * the mesher would still pay for every face of the hidden limbs. A voxel goes
 * when the canopy covers it and `margin` voxels around it on all six axes.
 */
export function hideInside(wood: Vol, canopy: Vol, margin = 2): void {
  const buried = buriedBy(canopy, margin);
  wood.each((x, y, z) =>
    buried(x, y, z)
      ? 0
      : -1,
  );
}

/** Whether a voxel sits deep enough inside `canopy` for hideInside to clear it. */
function buriedBy(canopy: Vol, margin: number): (x: number, y: number, z: number) => boolean {
  const leafy = (x: number, y: number, z: number) => canopy.get(x, y, z) !== 0;
  return (x, y, z) =>
    leafy(x, y, z) &&
    leafy(x + margin, y, z) &&
    leafy(x - margin, y, z) &&
    leafy(x, y + margin, z) &&
    leafy(x, y - margin, z) &&
    leafy(x, y, z + margin) &&
    leafy(x, y, z - margin);
}

/**
 * The wood hideInside(wood, canopy, margin) is about to clear, as a volume of the canopy's size: the
 * limbs a leafless tree shows. Call it before hideInside. The leafless variants of the broadleaf
 * trees draw it as their `branches` part, so no hole is left where the crown used to hide the wood.
 */
export function buriedWood(ctx: BuildContext, wood: Vol, canopy: Vol, margin = 2): Vol {
  const out = new Vol(ctx, canopy.min, canopy.max);
  const buried = buriedBy(canopy, margin);
  wood.each((x, y, z, c) => {
    if (buried(x, y, z)) out.set(x, y, z, c);
    return -1;
  });
  return out;
}

/**
 * A leafless crown's twigs: from each lobe of the lost canopy, a bough from near the stem to the
 * lobe's centre, and a fan of short twigs through it. Hash-driven, so a bare tree is the same
 * every build and the stateful generators of the leafy tree are never touched.
 */
export function bareCrown(ctx: BuildContext, branches: Vol, lobes: Lobe[], bark: LPaint, seed: number, radius = 1.1, fan = 3): void {
  lobes.forEach(([[cx, cy, cz], [rx, ry, rz]], i) => {
    branches.line([cx * 0.3, cy - ry * 0.8, cz * 0.3], [cx, cy, cz], radius, bark);
    for (let k = 0; k < fan; k++) {
      const a = ctx.hash3(i, k, 0, seed) * Math.PI * 2;
      const up = 0.15 + ctx.hash3(i, k, 1, seed) * 0.55;
      const reach = 0.55 + ctx.hash3(i, k, 2, seed) * 0.4;
      branches.line([cx, cy, cz], [cx + Math.cos(a) * rx * reach, cy + ry * up, cz + Math.sin(a) * rz * reach], radius * 0.7, bark);
    }
  });
}

/** A vertical cylinder rasterised on a coarse plan grid (`step` voxels) for broad, chunky facets. */
export function chunkyCyl(v: Vol, cx: number, cz: number, r: number, y0: number, y1: number, p: number | ((x: number, y: number, z: number) => number), step = 2): void {
  const lo = Math.floor((-r - step) / step) * step;
  for (let gz = lo; gz <= r + step; gz += step)
    for (let gx = lo; gx <= r + step; gx += step) {
      if ((gx + step / 2 - cx) ** 2 + (gz + step / 2 - cz) ** 2 > r * r) continue;
      v.box(gx, y0, gz, gx + step - 1, y1, gz + step - 1, p);
    }
}

/** Flat 1-voxel litter patches (2–3 voxels across) scattered in a ring, clipped to a square half-size. */
export function litter(ctx: BuildContext, v: Vol, names: string[], seed: number, rIn: number, rOut: number, half: number, n: number): void {
  for (let i = 0; i < n; i++) {
    const a = ctx.hash3(i, 0, 0, seed) * Math.PI * 2;
    const d = rIn + ctx.hash3(i, 1, 0, seed) * (rOut - rIn);
    const x = Math.round(Math.cos(a) * d);
    const z = Math.round(Math.sin(a) * d);
    const w = 2 + Math.floor(ctx.hash3(i, 2, 0, seed) * 2);
    const col = ctx.c(names[Math.floor(ctx.hash3(i, 3, 0, seed) * names.length)]!);
    for (let dz = 0; dz < 2; dz++)
      for (let dx = 0; dx < w; dx++) {
        const px = x + dx;
        const pz = z + dz;
        if (px < -half || px >= half || pz < -half || pz >= half) continue;
        if (v.get(px, 0, pz) === 0) v.set(px, 0, pz, col);
      }
  }
}

/**
 * One small glowing mushroom at (x, z) on the ground: size 0 is a single
 * glowing bead, 1 a 2 × 2 cap, 2 a 3 × 3 cap with a bright crown.
 */
export function glowcap(ctx: BuildContext, v: Vol, x: number, z: number, size: number, stem: number): void {
  const c = ctx.c;
  for (let y = 0; y < stem; y++) v.set(x, y, z, c("glowcap.stem"));
  if (size <= 0) {
    v.set(x, stem, z, c("glowcap.light"));
  } else if (size === 1) {
    v.box(x, stem, z, x + 1, stem, z + 1, c("glowcap.mid"));
    v.set(x, stem + 1, z, c("glowcap.light"));
  } else {
    v.box(x - 1, stem, z - 1, x + 1, stem, z + 1, c("glowcap.mid"));
    v.set(x, stem + 1, z, c("glowcap.light"));
  }
}

// ---------------------------------------------------------------- birch

/**
 * An autumn birch: a slender white trunk with dark dashes that runs up
 * through an airy golden canopy of separate clumps on short upswept branches,
 * a few clumps trailing down like weeping twigs. `s` scales the whole tree
 * (1 is about 6 m). `bare` builds the leafless winter tree: the trunk, and a `branches` part of
 * the limbs the crown hid plus bare twigs, with no canopy.
 */
export function birch(ctx: BuildContext, seed: number, s: number, bare = false): BuildResult {
  const c = ctx.c;
  const r = ctx.rng(seed);
  const H = Math.round(96 * s);
  const leader = Math.round(H * 0.9);
  const phase = r() * Math.PI * 2;
  // A gentle S-curve, kept well inside the 1 × 1 footprint.
  const cx = (y: number) => Math.sin((y / H) * Math.PI * 1.3 + phase) * 1.6 * s;
  const cz = (y: number) => Math.sin((y / H) * Math.PI * 0.9 + phase * 0.5) * 1.1 * s;
  const rad = (y: number) => (y < 3 ? 0.6 : 0) + (2.3 + 1.8 * s) * (1 - (Math.max(0, y) / leader) * 0.5);

  const trunk = new Vol(ctx, [-16, -3, -16], [16, H, 16]);
  const bark = c("birch.bark");
  const mark = c("birch.mark");
  // Dark dashes: 1-voxel rows across a sixth of the girth; a rough dark foot.
  const birchPaint = (x: number, y: number, z: number) => {
    const a = Math.atan2(z + 0.5 - cz(y), x + 0.5 - cx(y));
    const sector = Math.floor((a / Math.PI + 1) * 3);
    if (y < 4) return ctx.hash3(sector, y >> 1, 0, seed + 1) < 0.6 ? mark : bark;
    const band = Math.floor(y / 4);
    if (y % 4 === 0 && ctx.hash3(sector, band, 0, seed + 2) < 0.3) return mark;
    if (y % 4 === 1 && ctx.hash3(sector, band, 0, seed + 2) < 0.08) return mark;
    return bark;
  };
  for (let y = -3; y <= leader; y++) {
    const rr = rad(y);
    const ox = cx(y);
    const oz = cz(y);
    for (let z = Math.floor(oz - rr); z <= Math.ceil(oz + rr); z++)
      for (let x = Math.floor(ox - rr); x <= Math.ceil(ox + rr); x++)
        if ((x + 0.5 - ox) ** 2 + (z + 0.5 - oz) ** 2 <= rr * rr) trunk.set(x, y, z, birchPaint(x, y, z));
  }

  // Tiers of clumps on short upswept branches, offset tier to tier so the
  // white trunk shows between them; a crown around the leader.
  const lobes: Lobe[] = [];
  const twig = (x: number, y: number, z: number) => (Math.hypot(x - cx(y), z - cz(y)) > 4 * s + 1 ? mark : bark);
  const tiers: [number, number, number, number][] = s > 0.8
    ? [
        [0.42, 2, 12, 0],
        [0.6, 3, 11, 1],
        [0.77, 2, 8.5, 2.2],
      ]
    : [
        [0.5, 2, 11, 0.4],
        [0.72, 2, 9, 2],
      ];
  const strands: [number, number, number, number][] = [];
  for (const [ty, n, dist, rot] of tiers) {
    for (let i = 0; i < n; i++) {
      const a = phase + rot + (i / n) * Math.PI * 2 + (r() - 0.5) * 0.5;
      const d = dist * s;
      const y = H * ty + (r() - 0.5) * 3 * s;
      const by = y - 7 * s;
      const end: V3 = [cx(by) + Math.cos(a) * d, y, cz(by) + Math.sin(a) * d];
      trunk.line([cx(by), by, cz(by)], end, (t) => (0.9 + 0.4 * s) * (1 - t * 0.4), twig);
      const lr = (10 + r() * 2) * s + 1.5;
      lobes.push([end, [lr, lr * 0.87, lr]]);
      // Weeping strand on the outer side of occasional clumps.
      if (ctx.hash3(lobes.length, 0, 0, seed + 4) < 0.28) {
        const sa = a + (ctx.hash3(lobes.length, 1, 0, seed + 4) - 0.5) * 1.2;
        strands.push([end[0] + Math.cos(sa) * lr * 0.6, end[2] + Math.sin(sa) * lr * 0.6, y - lr * 1.5, y]);
      }
    }
  }
  lobes.push([[cx(leader), H * 0.89, cz(leader)], [9 * s + 1.5, 9 * s + 1, 9 * s + 1.5]]);
  const field = lobeField(ctx, lobes, seed, 0.2);
  const inside = (x: number, y: number, z: number) => {
    let d = field(x, y, z);
    for (const [sx, sz, y0, y1] of strands) if (y >= y0 && y <= y1) d = Math.min(d, (Math.hypot(x - sx, z - sz) / 2.6) ** 2);
    return d;
  };
  const y0 = Math.floor(H * 0.3) - 6;
  const canopy = new Vol(ctx, [-30, y0, -30], [30, H + 6, 30]);
  clumps(
    ctx,
    canopy,
    s > 0.8 ? 5 : 4,
    inside,
    {
      top: ["birch.leaf", "birch.leaf_light", "birch.leaf_light", "birch.leaf_light"],
      mid: ["birch.leaf_dark", "birch.leaf", "birch.leaf", "birch.leaf_light"],
      under: ["birch.leaf_dark", "birch.leaf_dark", "birch.leaf"],
    },
    seed + 5,
  );
  const branches = bare ? buriedWood(ctx, trunk, canopy) : undefined;
  hideInside(trunk, canopy);
  if (branches) {
    bareCrown(ctx, branches, lobes, bark, seed + 12, 0.9);
    return { parts: [trunk.part("trunk"), branches.part("branches", {}, [0, 0, 0])] };
  }
  return { parts: [trunk.part("trunk"), canopy.part("canopy", { sway: { fromY: 0, ramp: H + 6 - y0 } }, [0, 0, 0])] };
}

// ---------------------------------------------------------------- maple

/**
 * An autumn maple: a stout flared trunk, four thick limbs and a broad round canopy of red and orange
 * clumps. `bare` builds the leafless tree: the trunk and a `branches` part, no canopy.
 */
export function maple(ctx: BuildContext, seed: number, bare = false): BuildResult {
  const r = ctx.rng(seed);
  const bark = groovedBark(ctx, seed, 7, 10);
  const trunk = new Vol(ctx, [-20, -3, -20], [20, 64, 20]);
  // A stout bole in constant-radius sections, buttress stubs at the foot.
  trunk.cyl(0, 0, 6.2, -3, 1, bark);
  trunk.cyl(0, 0, 5.3, 2, 14, bark);
  trunk.cyl(0, 0, 4.8, 15, 40, bark);
  for (let i = 0; i < 4; i++) {
    const a = (i / 4) * Math.PI * 2 + 0.3 + ctx.hash3(i, 0, 0, seed) * 0.6;
    trunk.cyl(Math.cos(a) * 5.4, Math.sin(a) * 5.4, 2.3, -3, 3, bark);
  }
  const limbs: [V3, number][] = [];
  for (let i = 0; i < 4; i++) {
    const a = (i / 4) * Math.PI * 2 + 0.4 + r() * 0.5;
    limbs.push([[Math.cos(a) * 14, 50 + r() * 6, Math.sin(a) * 13], 2.8]);
  }
  limbs.push([[2, 62, -1], 3.2]);
  for (const [to, rr] of limbs) trunk.line([0, 34, 0], to, rr, bark);

  const lobes: Lobe[] = [[[0, 60, 0], [25, 18, 24]]];
  for (let i = 0; i < 5; i++) {
    const a = (i / 5) * Math.PI * 2 + r() * 0.6;
    const d = 14 + r() * 3;
    lobes.push([[Math.cos(a) * d, 52 + r() * 10, Math.sin(a) * d], [13 + r() * 2, 11 + r() * 2, 13 + r() * 2]]);
  }
  lobes.push([[-3, 76, 2], [15, 11, 14]]);
  const canopy = new Vol(ctx, [-40, 32, -40], [40, 92, 40]);
  clumps(
    ctx,
    canopy,
    7,
    lobeField(ctx, lobes, seed, 0.15),
    {
      top: ["maple.red", "maple.orange", "maple.orange"],
      mid: ["maple.red", "maple.red", "maple.orange", "maple.dark"],
      under: ["maple.dark", "maple.dark", "maple.red"],
    },
    seed + 5,
    0.22,
    0.25,
  );
  const branches = bare ? buriedWood(ctx, trunk, canopy) : undefined;
  hideInside(trunk, canopy);
  // Fallen leaves at the foot, inside the footprint.
  litter(ctx, trunk, ["leaf.litter_red", "leaf.litter_orange", "leaf.litter_red"], seed + 6, 5.5, 8, 8, 9);
  if (branches) {
    bareCrown(ctx, branches, lobes, bark, seed + 12, 1.6);
    return { parts: [trunk.part("trunk"), branches.part("branches", {}, [0, 0, 0])] };
  }
  return { parts: [trunk.part("trunk"), canopy.part("canopy", { sway: { fromY: 0, ramp: 60 } }, [0, 0, 0])] };
}

// ---------------------------------------------------------------- apple

/**
 * An orchard apple tree: a short twisted trunk forking low, a wide domed canopy, red fruit on its
 * surface and a few blossoms. `bare` builds the leafless tree: the trunk and a `branches` part, no
 * canopy, fruit or windfalls.
 */
export function appleTree(ctx: BuildContext, seed: number, bare = false): BuildResult {
  const c = ctx.c;
  const r = ctx.rng(seed);
  const bark = groovedBark(ctx, seed, 4, 0);
  const trunk = new Vol(ctx, [-20, -3, -20], [20, 48, 20]);
  // A short trunk in three offset blocks: the jogs read as a gnarled, twisted bole.
  trunk.cyl(0, 0, (y) => (y < 2 ? 5 : 4.4), -3, 6, bark);
  trunk.cyl(1, -0.5, 4, 7, 12, bark);
  trunk.cyl(0.5, -1.5, 3.7, 13, 17, bark);
  // Two root knuckles.
  trunk.line([0, 1, 0], [6.5, -1, 2.5], 2, bark);
  trunk.line([0, 1, 0], [-3, -1, -6.5], 2, bark);
  // Three kinked limbs.
  const fork: V3 = [0.5, 16, -1.5];
  for (let i = 0; i < 3; i++) {
    const a = (i / 3) * Math.PI * 2 + 0.3 + r() * 0.4;
    const mid: V3 = [Math.cos(a) * 8 + (r() - 0.5) * 3, 25 + r() * 3, Math.sin(a) * 8 + (r() - 0.5) * 3];
    const end: V3 = [Math.cos(a + 0.35) * 14, 37 + r() * 3, Math.sin(a + 0.35) * 14];
    trunk.line(fork, mid, 2.3, bark);
    trunk.line(mid, end, 1.5, bark);
  }

  const lobes: Lobe[] = [[[0, 40, 0], [24, 12, 23]]];
  for (let i = 0; i < 4; i++) {
    const a = (i / 4) * Math.PI * 2 + 0.8 + r() * 0.5;
    lobes.push([[Math.cos(a) * 12, 39 + r() * 3, Math.sin(a) * 12], [13 + r() * 2, 10, 13 + r() * 2]]);
  }
  lobes.push([[2, 46, -2], [15, 8, 14]]);
  const canopy = new Vol(ctx, [-36, 24, -36], [36, 60, 36]);
  const m = 4;
  const cells = clumps(
    ctx,
    canopy,
    m,
    lobeField(ctx, lobes, seed, 0.3),
    {
      top: ["apple.leaf", "apple.leaf_light", "apple.leaf_light"],
      mid: ["apple.leaf", "apple.leaf", "apple.leaf_light"],
      under: ["apple.leaf", "oak.dark", "apple.leaf"],
    },
    seed + 5,
    0.22,
    0.25,
  );
  const branches = bare ? buriedWood(ctx, trunk, canopy) : undefined;
  hideInside(trunk, canopy);
  if (branches) {
    bareCrown(ctx, branches, lobes, bark, seed + 12, 1.3);
    return { parts: [trunk.part("trunk"), branches.part("branches", {}, [0, 0, 0])] };
  }
  // Apples: 3-voxel fruit hanging on the sides of the canopy, each in the
  // empty macro cell beside a leaf clump and flush against it. Filling most of
  // a 4-voxel cell keeps the red dots at the 4× LOD as well.
  const fruit = c("apple.fruit");
  const partial = new Vol(ctx, canopy.min, canopy.max);
  const full = new Vol(ctx, canopy.min, canopy.max);
  const blossom = c("apple.blossom");
  const sides: V3[] = [
    [1, 0, 0],
    [-1, 0, 0],
    [0, 0, 1],
    [0, 0, -1],
  ];
  for (const k of cells) {
    const [mx, my, mz] = k.split(",").map(Number) as V3;
    if (ctx.hash3(mx, my, mz, seed + 7) > 0.2) continue;
    const [dx, , dz] = sides[Math.floor(ctx.hash3(mx, my, mz, seed + 8) * 4)]!;
    if (cells.has(`${mx + dx},${my},${mz + dz}`)) continue;
    const x0 = (mx + dx) * m + (dx < 0 ? 1 : 0) + (dx === 0 ? Math.floor(ctx.hash3(mx, my, mz, seed + 9) * 2) : 0);
    const z0 = (mz + dz) * m + (dz < 0 ? 1 : 0) + (dz === 0 ? Math.floor(ctx.hash3(mx, my, mz, seed + 10) * 2) : 0);
    // Two leaf faces can fill the same fruit cell. Keep both on one layer.
    const crop = ctx.hash3(mx + dx, my, mz + dz, seed + 11) < 0.5 ? partial : full;
    crop.box(x0, my * m, z0, x0 + 2, my * m + 2, z0 + 2, fruit);
  }
  // Blossoms: small pale patches on the sunlit top.
  const hit = (dir: V3, from: V3): V3 | undefined => {
    let last: V3 | undefined;
    for (let s = 0; s < 40; s++) {
      const q: V3 = [Math.round(from[0] + dir[0] * s), Math.round(from[1] + dir[1] * s), Math.round(from[2] + dir[2] * s)];
      if (canopy.get(...q) === 0) return last ? q : undefined;
      last = q;
    }
    return undefined;
  };
  for (let i = 0; i < 7; i++) {
    const a = ctx.hash3(i, 0, 0, seed + 8) * Math.PI * 2;
    const e = 0.6 + ctx.hash3(i, 1, 0, seed + 8) * 0.7;
    const q = hit([Math.cos(a) * Math.cos(e), Math.sin(e), Math.sin(a) * Math.cos(e)], [0, 40, 0]);
    if (!q) continue;
    canopy.box(q[0], q[1] - 1, q[2], q[0] + 1, q[1] - 1, q[2] + 1, blossom);
  }
  // Windfalls at the foot: their own part, with the sway ramp starting above
  // them so the fruit colour does not move.
  const fallen = new Vol(ctx, [-8, 0, -8], [7, 2, 7]);
  for (const [x, z] of [
    [5, 3],
    [-7, -2],
    [2, -7],
  ] as [number, number][])
    fallen.box(x, 0, z, x + 1, 1, z + 1, fruit);
  return {
    parts: [
      trunk.part("trunk"),
      canopy.part("canopy", { sway: { fromY: 0, ramp: 36 } }, [0, 0, 0]),
      partial.part("fruit_partial", { sway: { fromY: 0, ramp: 36 } }),
      full.part("fruit_full", { sway: { fromY: 0, ramp: 36 } }),
      fallen.part("windfalls", { sway: { fromY: 8, ramp: 1 } }),
    ],
  };
}

// ---------------------------------------------------------------- giant mushroom

/**
 * The glade landmark: a thick stem with a drooping ring, a broad red cap built
 * as chunky terraces (2-voxel plan steps, 3-voxel rises) with white spots, a
 * curled dark rim and gills underneath; glowcaps at its foot.
 */
export function giantMushroom(ctx: BuildContext, seed: number): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-28, -3, -28], [28, 66, 28]);
  const stem = c("giant.stem");
  const gill = c("giant.gill");
  const cap = c("giant.cap");
  const capDark = c("giant.cap_dark");
  const capBase = 46;
  const capTop = 64;
  const R = 23;
  // Stem: a flared foot, a straight thick column with one jog, swelling under the cap.
  chunkyCyl(v, 0, 0, 10, -3, 1, stem);
  chunkyCyl(v, 0, 0, 8.6, 2, 4, stem);
  chunkyCyl(v, 0, 0, 7.4, 5, 24, stem);
  chunkyCyl(v, 1, 0, 7.4, 25, 40, stem);
  chunkyCyl(v, 1, 0, 8.4, 41, capBase, stem);
  // An earthy collar at the foot, in broad clusters.
  v.each((x, y, z, col) => (col === stem && y <= 1 && ctx.noise2(Math.atan2(z, x) * 2.2, 0.5, seed) > 0.45 ? gill : -1));
  // The ring: a skirt that hangs from the stem and flares at its hem.
  chunkyCyl(v, 1, 0, 9, 33, 34, stem);
  chunkyCyl(v, 1, 0, 10.4, 30, 32, stem);
  chunkyCyl(v, 1, 0, 11, 29, 29, gill);
  // Cap terraces: radius per 3-voxel rise from a flattened dome profile,
  // rasterised on a 2-voxel plan grid for chunky steps.
  const capR = (y: number) => {
    const t = Math.min(1, Math.max(0, (y - capBase) / (capTop - capBase)));
    return R * Math.sqrt(Math.max(0, 1 - t ** 2.6));
  };
  for (let y0 = capBase; y0 <= capTop; y0 += 3) {
    const rr = capR(y0 + 1.5);
    if (rr < 2) continue;
    for (let gz = -R - 2; gz <= R + 2; gz += 2)
      for (let gx = -R - 2; gx <= R + 2; gx += 2) {
        if ((gx + 1 - 0.8) ** 2 + (gz + 1) ** 2 > rr * rr) continue;
        v.box(gx, y0, gz, gx + 1, Math.min(capTop, y0 + 2), gz + 1, cap);
      }
  }
  // Curled rim: a darker band hanging two voxels below the cap edge.
  for (let gz = -R - 2; gz <= R + 2; gz += 2)
    for (let gx = -R - 2; gx <= R + 2; gx += 2) {
      const d = Math.hypot(gx + 1 - 0.8, gz + 1);
      if (d <= R && d > R - 3.2) v.box(gx, capBase - 2, gz, gx + 1, capBase - 1, gz + 1, capDark);
    }
  // Gills: the flat underside inside the rim.
  for (let z = -R; z <= R; z++)
    for (let x = -R; x <= R; x++) {
      const d = Math.hypot(x + 0.5 - 0.8, z + 0.5);
      if (d <= 8 || d > R - 3) continue;
      if (v.get(x, capBase, z) === 0) continue;
      v.set(x, capBase, z, gill);
    }
  // Cap colour: big white spots on the dome.
  const spots: [V3, number][] = [];
  for (let i = 0; i < 10; i++) {
    const a = (i / 10) * Math.PI * 2 + ctx.hash3(i, 0, 0, seed + 3) * 0.6;
    const t = 0.15 + ctx.hash3(i, 1, 0, seed + 3) * 0.6;
    const y = capBase + t * (capTop - capBase);
    const rr = capR(y);
    spots.push([[0.8 + Math.cos(a) * rr, y, Math.sin(a) * rr], 3 + ctx.hash3(i, 2, 0, seed + 3) * 1.8]);
  }
  for (let i = 0; i < 4; i++) {
    const a = (i / 4) * Math.PI * 2 + 0.9;
    const y = capTop - 4 - (i % 2) * 3;
    const rr = capR(y) * 0.8;
    spots.push([[0.8 + Math.cos(a) * rr, y + 2, Math.sin(a) * rr], 3]);
  }
  spots.push([[0.8 + 4, capTop, -3], 3.5]);
  // A darker band low on the cap.
  v.each((x, y, z, col) => (col === cap && y < capBase + 3 && ctx.noise2(Math.atan2(z, x) * 2, 0.5, seed + 4) > 0.4 ? capDark : -1));
  // Spots by whole 2 × 2 cap columns: a column whose top sits inside a spot
  // turns white over its top terrace (the top face and that riser), so spots
  // read as clean blocks that wrap the step edges, never as slivers.
  const spot = c("giant.spot");
  for (let gz = -R - 2; gz <= R + 2; gz += 2)
    for (let gx = -R - 2; gx <= R + 2; gx += 2) {
      let top = capTop;
      while (top >= capBase && v.get(gx, top, gz) === 0) top--;
      if (top < capBase) continue;
      const hit = spots.some(([[px, py, pz], sr]) => (gx + 1 - px) ** 2 + ((top + 0.5 - py) * 0.8) ** 2 + (gz + 1 - pz) ** 2 <= sr * sr);
      if (!hit) continue;
      for (let y = top - 2; y <= top; y++)
        for (let dz = 0; dz < 2; dz++)
          for (let dx = 0; dx < 2; dx++) {
            const col = v.get(gx + dx, y, gz + dz);
            if (col === cap || col === capDark) v.set(gx + dx, y, gz + dz, spot);
          }
    }
  // Glowcaps at the foot, inside the 2 × 2 footprint.
  const caps: [number, number, number, number][] = [
    [11, 6, 2, 3],
    [13, 10, 1, 2],
    [9, 12, 0, 1],
    [-12, 8, 2, 4],
    [-10, 13, 1, 2],
    [-12, -9, 2, 3],
    [-8, -13, 0, 1],
    [12, -11, 1, 2],
  ];
  for (const [x, z, size, h] of caps) glowcap(ctx, v, x, z, size, h);
  return { parts: [v.part("mushroom")] };
}

// ---------------------------------------------------------------- beehive tree

/** The meadow landmark: an old broad tree with a hollow in its trunk and a big wild hive under a long limb. */
export function beehiveTree(ctx: BuildContext, seed: number, bare = false): BuildResult {
  const c = ctx.c;
  const bark = groovedBark(ctx, seed, 9, 14);
  const trunk = new Vol(ctx, [-36, -3, -36], [36, 80, 36]);
  // A broad bole in constant-radius sections (cheap to mesh), buttress roots
  // as stepped stubs.
  trunk.cyl(0, 0, 8.6, -3, 3, bark);
  trunk.cyl(0, 0, 7.2, 4, 60, bark);
  for (let i = 0; i < 5; i++) {
    const a = (i / 5) * Math.PI * 2 + 0.5 + ctx.hash3(i, 0, 0, seed) * 0.5;
    const [dx, dz] = [Math.cos(a), Math.sin(a)];
    for (let j = 0; j < 2; j++) {
      const d = 8.8 + j * 3;
      trunk.cyl(dx * d, dz * d, 3.2 - j * 0.8, -3, 5 - j * 3, bark);
    }
  }
  // Limbs up into the crown (their buried lengths are culled later) and the
  // long hive limb toward +X+Z, into the preview's 3/4 view.
  for (const [a, b, rr] of [
    [[0, 54, 0], [-18, 64, 8], 3.2],
    [[0, 56, 0], [14, 68, -10], 3.2],
    [[0, 58, 0], [2, 76, -2], 3.6],
    [[0, 52, 0], [-8, 60, -18], 2.8],
  ] as [V3, V3, number][])
    trunk.line(a, b, rr, bark);
  const hx = 23;
  const hz = 15;
  trunk.line([3, 44, 3], [hx, 51, hz], 2.7, bark);
  trunk.line([hx, 51, hz], [30, 57, 20], 1.8, bark);

  // The hollow: an oval opening on the front, a raised callus lip, dark inside.
  const hy = 16;
  const lip = c("bark.light");
  for (let y = hy - 8; y <= hy + 8; y++)
    for (let x = -6; x <= 6; x++) {
      const e = (x / 4.2) ** 2 + ((y - hy) / 6.5) ** 2;
      if (e <= 1) {
        for (let z = 2; z <= 10; z++) trunk.set(x, y, z, 0);
        trunk.set(x, y, 1, c("cave.dark"));
      } else if (e <= 1.75) {
        let z = 10;
        while (z > 0 && trunk.get(x, y, z) === 0) z--;
        if (z > 0) trunk.set(x, y, z + 1, lip);
      }
    }

  // The hive: a banded teardrop hanging from the limb.
  const top = 49;
  const len = 18;
  const mid = c("hive.mid");
  const dark = c("hive.dark");
  const band = c("hive.band");
  trunk.box(hx - 1, top - 1, hz - 1, hx + 1, top + 1, hz + 1, band);
  for (let i = 0; i < len; i++) {
    const t = i / (len - 1);
    const y = top - 1 - i;
    const rr = 2 + 4.6 * Math.sin(Math.PI * Math.min(1, 0.12 + t * 0.95)) ** 0.75;
    const ridge = i % 4 === 2;
    trunk.cyl(hx + 0.5, hz + 0.5, Math.round((rr + (ridge ? 0.8 : 0)) * 2) / 2, y, y, ridge ? band : i % 8 < 4 ? mid : dark);
  }
  // Entrance near the bottom, facing the camera.
  for (const [dx, dy] of [
    [0, 0],
    [1, 0],
    [0, 1],
    [1, 1],
  ] as [number, number][]) {
    let z = hz + 9;
    const y = top - len + 4 + dy;
    while (z > hz && trunk.get(hx + dx, y, z) === 0) z--;
    trunk.set(hx + dx, y, z, c("cave.dark"));
  }

  if (bare) return { parts: [trunk.part("trunk")] };

  // Canopy: a broad crown of a few big clumps, lifted clear of the hive.
  const lobes: Lobe[] = [
    [[0, 72, 0], [30, 14, 27]],
    [[-20, 64, 8], [17, 12, 16]],
    [[15, 68, -10], [18, 12, 17]],
    [[4, 84, -3], [19, 10, 17]],
    [[-8, 62, -18], [15, 10, 13]],
    [[-4, 63, 17], [14, 9, 12]],
  ];
  const canopy = new Vol(ctx, [-44, 48, -44], [44, 100, 44]);
  clumps(
    ctx,
    canopy,
    7,
    lobeField(ctx, lobes, seed, 0.15),
    {
      top: ["oak.light", "oak.sun", "oak.light"],
      mid: ["oak.mid", "oak.mid", "oak.light", "oak.dark"],
      under: ["oak.dark", "oak.dark", "oak.mid"],
    },
    seed + 5,
    0.22,
    0.25,
  );
  hideInside(trunk, canopy, 0);
  return { parts: [trunk.part("trunk"), canopy.part("canopy", { sway: { fromY: 0, ramp: 52 } }, [0, 0, 0])] };
}

// ---------------------------------------------------------------- deco

/** A tiny cluster of glowcaps: one tall, two medium, two beads, inside a 6 × 6 voxel patch. */
export function glowcapCluster(ctx: BuildContext): BuildResult {
  const v = new Vol(ctx, [-3, 0, -3], [2, 6, 2]);
  glowcap(ctx, v, 0, 0, 2, 3);
  glowcap(ctx, v, -3, 1, 1, 2);
  glowcap(ctx, v, 1, -3, 1, 1);
  glowcap(ctx, v, 2, 2, 0, 1);
  glowcap(ctx, v, -2, -2, 0, 1);
  return { parts: [v.part("glowcap")] };
}

/**
 * A forest-floor fern: four fronds rise from the centre, open into broad
 * sunlit blades (three voxels wide) and droop at the tips; two short fronds
 * on the diagonals and a fiddlehead in the middle. Built from straight runs so the mesh stays tiny.
 */
export function fern(ctx: BuildContext, seed: number): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-7, 0, -7], [7, 8, 7]);
  const mid = c("fern.mid");
  const light = c("fern.light");
  const fronds: [number, number][] = [
    [1, 0],
    [-1, 0],
    [0, 1],
    [0, -1],
  ];
  for (let f = 0; f < fronds.length; f++) {
    const [dx, dz] = fronds[f]!;
    const lift = ctx.hash3(f, 0, 0, seed) < 0.5 ? 0 : 1;
    const long = ctx.hash3(f, 1, 0, seed) < 0.5 ? 0 : 1;
    const at = (i: number, y0: number, y1: number, w: number, col: number) =>
      v.box(dx * i - dz * w, y0 + lift, dz * i - dx * w, dx * i + dz * w, y1 + lift, dz * i + dx * w, col);
    at(1, 0, 4, 0, mid); // rising stem
    at(2, 5, 5, 0, light); // the blade opens...
    for (let i = 3; i <= 3 + long; i++) at(i, 6, 6, 1, light); // ...widens...
    at(4 + long, 6, 6, 0, light); // ...narrows...
    at(5 + long, 4, 5, 0, mid); // ...and droops at the tip
  }
  // Two short fronds on the diagonals.
  for (const [dx, dz] of [
    [1, -1],
    [-1, 1],
  ] as [number, number][]) {
    v.box(dx, 0, dz, dx, 3, dz, mid);
    v.box(dx * 2, 4, dz * 2, dx * 3, 4, dz * 2, light);
  }
  // A fiddlehead in the middle.
  v.box(0, 0, 0, 0, 5, 0, mid);
  v.set(0, 6, 0, light);
  return { parts: [v.part("fern", { sway: { fromY: 0, ramp: 8 } })] };
}
