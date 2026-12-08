// A free-standing mossy stone arch on the sea-cliff headland: two thick
// pillars of coursed blocks, a round arch of voussoirs with a big keystone
// carved with the circle's spiral glyph, broken spandrels, moss hanging from
// the soffit. The east pillar is cracked through its front, with fallen
// fragments at its foot. The opening is 2.5 m wide and 3.75 m high.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";
import { ashlar, carveSpiral, chipEdges, dropBlock, weatherRuin, type AshlarOptions } from "../lib/ruins.ts";

const SEED = 6201;
const HALF = 20; // half opening (voxels): 2.5 m clear span
const P = 18; // pillar width
const D0 = -10; // depth range of pillars and arch
const D1 = 9;
const SPRING = 40; // springing line (top of the imposts)
const R_IN = HALF;
const R_OUT = HALF + 10;

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const v = new Vol(ctx, [-48, -4, -16], [47, 79, 15]);
  const mason: AshlarOptions = { course: 6, len: 10, seed: SEED, y0: -2, footing: 4 };
  const wall = ashlar(ctx, mason);

  // Pillars on a proud plinth, with a projecting impost course at the springing.
  for (const s of [-1, 1]) {
    const x0 = s < 0 ? -HALF - P : HALF;
    const x1 = x0 + P - 1;
    v.box(x0 - 2, -2, D0 - 2, x1 + 2, 4, D1 + 2, wall);
    v.box(x0, 5, D0, x1, SPRING - 4, D1, wall);
    v.box(x0 - 2, SPRING - 3, D0 - 2, x1 + 2, SPRING - 1, D1 + 2, c("ruin.light"));
    v.box(x0 - 2, SPRING - 3, D0 - 2, x1 + 2, SPRING - 3, D1 + 2, c("ruin.mid"));
  }

  // The arch ring: 13 voussoirs in alternating tones, the middle one replaced
  // by a tall keystone.
  const tones = [c("ruin.mid"), c("ruin.light"), c("ruin.mid"), c("ruin.dark"), c("ruin.light")];
  // Rasterised in 2 × 2 cells so the curve steps chunkily (and cheaply).
  for (let y = SPRING; y <= SPRING + R_OUT; y += 2)
    for (let x = -R_OUT; x < R_OUT; x += 2) {
      const dx = x + 1;
      const dy = y + 1 - SPRING;
      const r = Math.hypot(dx, dy);
      if (r < R_IN - 0.5 || r > R_OUT + 0.5) continue;
      const k = Math.min(12, Math.floor((Math.atan2(dy, dx) / Math.PI) * 13));
      v.box(x, y, D0, x + 1, y + 1, D1, tones[(k * 3 + (k > 6 ? 1 : 0)) % tones.length]!);
    }
  // Spandrels: coursed fill over the haunches, broken off in steps (lower on the east).
  for (let x = -HALF - P; x < HALF + P; x++)
    for (let y = SPRING; y <= SPRING + 22; y++) {
      const dx = x + 0.5;
      const r = Math.hypot(dx, y + 0.5 - SPRING);
      if (r <= R_OUT) continue;
      const west = x < 0;
      const step = Math.floor((Math.abs(dx) - 10) / 6);
      const limit = west ? SPRING + 24 - step * 3 : SPRING + 12 - step * 2;
      const jag = ctx.hash3(Math.floor(x / 5), 0, 0, SEED + 1) < 0.4 ? -6 : 0;
      if (y > limit + jag || Math.abs(dx) < 10) continue;
      v.box(x, y, D0, x, y, D1, wall);
    }
  // Keystone: proud of both faces and of the extrados.
  const KY0 = SPRING + R_IN - 2;
  const KY1 = SPRING + R_OUT + 3;
  for (let y = KY0; y <= KY1; y++)
    for (let x = -6; x <= 5; x++) {
      if (Math.hypot(x + 0.5, y + 0.5 - SPRING) < R_IN) continue;
      const crown = y === KY1 && (x === -6 || x === 5);
      if (crown) continue;
      v.box(x, y, D0 - 2, x, y, D1 + 2, c(y >= KY1 - 1 ? "ruin.mid" : "ruin.light"));
    }

  // The crack: a diagonal split down the east pillar's front, deep enough to shadow.
  const crack = (x: number, y: number) => {
    const t = (34 - y) / 28;
    if (t < 0 || t > 1) return false;
    const cx = 25 + t * 9 + Math.round(Math.sin(t * 9) * 1.5);
    return Math.abs(x - cx) < 1.1;
  };
  for (let y = 6; y <= 34; y++)
    for (let x = HALF; x < HALF + P; x++) {
      if (!crack(x, y)) continue;
      v.box(x, y, 2, x, y, D1 + 2, 0);
      v.set(x, y, 1, c("ruin.deep"));
    }
  // The corner beyond the crack has slumped: shift its front a voxel down and out.
  v.box(32, 30, 6, 37, 34, D1, 0);

  chipEdges(ctx, v, SEED + 2, 0.3);

  // Fallen fragments at the foot of the cracked pillar and a stray voussoir.
  const frag = [c("ruin.mid"), c("ruin.light"), c("ruin.dark")];
  const drops: [number, number, number, number, number][] = [
    [30, 12, 6, 4, 4],
    [36, 10, 4, 3, 3],
    [24, 12, 3, 2, 3],
    [33, -15, 5, 3, 4],
    [-40, 11, 5, 4, 4],
    [-45, -15, 4, 3, 3],
  ];
  for (const [i, [x, z, sx, sy, sz]] of drops.entries()) dropBlock(v, x, z, sx, sy, sz, frag[i % frag.length]!, 1, 30);

  const keep = (x: number, y: number, z: number) => x >= -7 && x <= 6 && y >= KY0 && z > D1;
  weatherRuin(ctx, v, { seed: SEED + 3, moss: 8, mossVar: 14, lichen: 0.52, y0: -2, foot: 3, keep });
  carveSpiral(ctx, v, [0, KY0 + 7, D1 + 2], [1, 0, 0], [0, 1, 0], [0, 0, 1], SEED + 4, 0.25);

  // Moss hanging from the soffit in 2 × 2 strands, and dripping over the faces of the ring.
  const mossCols = [c("ruin.moss"), c("forest.moss"), c("ruin.moss")];
  for (let x = -HALF; x < HALF; x += 2)
    for (let z = D0; z <= D1; z += 2) {
      const n = ctx.noise2(x / 6, z / 5, SEED + 5);
      if (n < 0.52 || ctx.hash3(x, 0, z, SEED + 9) < 0.3) continue;
      let y = SPRING;
      while (y < SPRING + R_OUT && v.get(x, y, z) === 0) y++;
      if (v.get(x, y, z) === 0) continue;
      const len = 2 + 2 * Math.floor((n - 0.5) * 2 * 6 * ctx.hash3(x >> 1, 0, z >> 1, SEED + 6));
      const col = mossCols[Math.floor(ctx.hash3(x >> 2, 1, z >> 2, SEED + 6) * mossCols.length)]!;
      v.box(x, y - len, z, x + 1, y, z + 1, col);
    }
  for (const z of [D0 - 1, D1 + 1])
    for (let x = -R_OUT; x < R_OUT; x += 2) {
      if (x >= -8 && x <= 6) continue; // keystone
      if (ctx.noise2(x / 5, z, SEED + 7) < 0.55) continue;
      // Top of the ring's face in this column, then a strand down over the face.
      const zi = z + (z < 0 ? 1 : -1);
      let y = SPRING + R_OUT + 1;
      while (y > SPRING && v.get(x, y, zi) === 0) y--;
      if (y <= SPRING) continue;
      const len = 2 * (2 + Math.floor(ctx.hash3(x, 2, z, SEED + 8) * 5));
      for (let k = 0; k < len; k++) if (v.get(x, y - k, zi) !== 0) v.box(x, y - k, z, x + 1, y - k, z, mossCols[(x >> 2) & 1]!);
    }

  return { parts: [v.part("arch")] };
}

export default {
  assetId: "prop.ruined_arch",
  version: 1,
  category: "prop",
  footprint: { width: 12, depth: 4 },
  blocksNavigation: false,
  provenance: {
    author: "symbios-3d-lead",
    tool: "symbios-voxel-pipeline",
    notes: "Free-standing mossy arch on the sea-cliff headland, about 4.5 m tall with a 2.5 × 3.75 m opening; spiral glyph on the keystone. blocksNavigation is false on purpose: creatures walk under the arch through the opening.",
  },
  build,
} satisfies AssetSource;
