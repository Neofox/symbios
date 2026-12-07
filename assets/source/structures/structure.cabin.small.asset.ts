// A small timber-framed cottage on a stone plinth: gable roof, hearth and
// chimney, two lit windows, bed, table, crates. Footprint 4 x 5 cells; the
// door is on the +Z (front) side. Split into cutaway groups so the observer
// can look inside: "walls_upper" (cutaway: upper) and "roof" (cutaway: roof).
//
// Levels: the floor boards are level 0 and their top sits half a voxel above
// the terrain, so the boards never z-fight the ground; a creature standing at
// the cell height sinks 3 mm into them. Walls rise to level 31 (2 m).
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol, type V3 } from "../lib/kit.ts";

const W0 = -30;
const W1 = 29;
const D0 = -38;
const D1 = 37;
const T = 3;
const TOP = 31;
const SPLIT = 14;
const EAVE = 33;
const OVER_X = 34;
const ROOF_Z0 = -42;
const ROOF_Z1 = 41;
const BOUNDS: [V3, V3] = [
  [-36, 0, -44],
  [35, 72, 43],
];
const JOINT: V3 = [0, 0.5, 0];

type Side = "front" | "back" | "left" | "right";
interface Opening {
  side: Side;
  a0: number;
  a1: number;
  y0: number;
  y1: number;
  kind: "window" | "door";
}
const OPENINGS: Opening[] = [
  { side: "front", a0: -6, a1: 5, y0: 1, y1: 25, kind: "door" },
  { side: "back", a0: -21, a1: -12, y0: 14, y1: 23, kind: "window" },
  { side: "back", a0: 9, a1: 18, y0: 14, y1: 23, kind: "window" },
  { side: "left", a0: -8, a1: 3, y0: 14, y1: 23, kind: "window" },
  { side: "front", a0: 14, a1: 21, y0: 15, y1: 22, kind: "window" },
];
const HEARTH = { z0: -7, z1: 4 };

/** Wall cell → side, along-wall coordinate, depth from the outer face. */
function wallCell(x: number, z: number): { side: Side; along: number; layer: number } | undefined {
  if (x < W0 || x > W1 || z < D0 || z > D1) return undefined;
  const dl = x - W0;
  const dr = W1 - x;
  const db = z - D0;
  const df = D1 - z;
  const m = Math.min(dl, dr, db, df);
  if (m >= T) return undefined;
  if (m === db) return { side: "back", along: x, layer: db };
  if (m === df) return { side: "front", along: x, layer: df };
  if (m === dl) return { side: "left", along: z, layer: dl };
  return { side: "right", along: z, layer: dr };
}

/** Outward position for a side at a given layer (negative layers are outside the wall). */
function sidePos(side: Side, along: number, layer: number): [number, number] {
  switch (side) {
    case "back":
      return [along, D0 + layer];
    case "front":
      return [along, D1 - layer];
    case "left":
      return [W0 + layer, along];
    case "right":
      return [W1 - layer, along];
  }
}

function roofTop(x: number): number {
  const d = Math.abs(x + 0.5);
  return EAVE + Math.floor((OVER_X - d) * 0.8);
}

function build(ctx: BuildContext): BuildResult {
  const c = ctx.c;
  const lower = new Vol(ctx, ...BOUNDS);
  const upper = new Vol(ctx, ...BOUNDS);
  const roof = new Vol(ctx, ...BOUNDS);
  const chimney = new Vol(ctx, ...BOUNDS);
  const put = (x: number, y: number, z: number, p: number) => (y >= SPLIT ? upper : lower).set(x, y, z, p);
  const h = (a: number, b: number, cc: number, s: number) => ctx.hash3(a, b, cc, s);

  const stone = (along: number, y: number, s: number) => {
    const course = Math.floor(y / 2);
    const len = 5 + (course % 2);
    const off = course * 3;
    const a = along + off;
    const block = Math.floor(a / len);
    if (((a % len) + len) % len === 0 && y % 2 === 1) return c("stone.deep");
    const r = h(block, course, s, 31);
    return c(r < 0.45 ? "stone.mid" : r < 0.75 ? "stone.light" : r < 0.92 ? "stone.dark" : "stone.moss");
  };
  const plank = (along: number, y: number, s: number) => {
    const row = Math.floor((y - 5) / 3);
    if ((y - 5) % 3 === 2) return c("plank.dark");
    const seg = Math.floor((along + row * 7 + 40) / 13);
    const r = h(row, seg, s, 41);
    return c(r < 0.5 ? "plank.mid" : r < 0.8 ? "plank.light" : "plank.dark");
  };
  const beam = (a: number, b: number) => c(h(a, b, 0, 51) < 0.75 ? "beam.mid" : "beam.dark");

  const opening = (side: Side, along: number, y: number) =>
    OPENINGS.find((o) => o.side === side && along >= o.a0 && along <= o.a1 && y >= o.y0 && y <= o.y1);
  const nearOpening = (side: Side, along: number, y: number) =>
    OPENINGS.find((o) => o.side === side && along >= o.a0 - 1 && along <= o.a1 + 1 && y >= o.y0 - 1 && y <= o.y1 + 1);
  const isPost = (along: number, side: Side) => {
    const span = side === "front" || side === "back" ? [W0, W1] : [D0, D1];
    const [s0, s1] = span as [number, number];
    if (along - s0 < 4 || s1 - along < 4) return true;
    // Studs flanking the middle of long walls.
    const mid = Math.round((s0 + s1) / 2);
    return Math.abs(along - mid) <= 0 && side !== "front" && side !== "back";
  };

  // ---- floor boards (level 0) and plinth footing
  for (let z = D0 - 1; z <= D1 + 1; z++)
    for (let x = W0 - 1; x <= W1 + 1; x++) {
      const w = wallCell(x, z);
      if (!w && x >= W0 && x <= W1 && z >= D0 && z <= D1) {
        const board = Math.floor((x - W0) / 4);
        const seg = Math.floor((z + board * 9 + 80) / 18);
        if ((x - W0) % 4 === 3) lower.set(x, 0, z, c("beam.mid"));
        else lower.set(x, 0, z, c(h(board, seg, 0, 61) < 0.55 ? "plank.dark" : h(board, seg, 1, 61) < 0.6 ? "plank.mid" : "beam.mid"));
      } else lower.set(x, 0, z, stone(x + z, 0, 7));
    }
  // Woven rug along the walk from the door.
  for (let z = -14; z <= 22; z++)
    for (let x = -10; x <= 9; x++) {
      const e = ((x + 0.5) / 10.5) ** 2 + ((z - 4) / 18.5) ** 2;
      if (e > 1) continue;
      const border = e > 0.78;
      const stripe = ((z + 40) % 6) < 2;
      lower.set(x, 0, z, c(border ? "cloth.blue" : stripe ? "cloth.cream" : (x + z) % 2 === 0 ? "cloth.blue_light" : "cloth.blue"));
    }

  // ---- walls
  for (let z = D0 - 2; z <= D1 + 2; z++)
    for (let x = W0 - 2; x <= W1 + 2; x++) {
      const w = wallCell(x, z);
      if (!w) continue;
      const { side, along, layer } = w;
      const hearthWall = side === "right" && along >= HEARTH.z0 && along <= HEARTH.z1;
      for (let y = 1; y <= TOP; y++) {
        const o = opening(side, along, y);
        if (o) {
          if (o.kind === "window" && layer === 1) {
            const midA = Math.floor((o.a0 + o.a1) / 2);
            const midY = Math.floor((o.y0 + o.y1) / 2);
            put(x, y, z, along === midA || y === midY ? c("beam.dark") : c("glass.glow"));
          }
          continue;
        }
        let col: number;
        if (y <= 3 || hearthWall) col = stone(along, y, layer);
        else if (isPost(along, side)) col = layer === 0 && (along % 3 === 0) ? c("beam.dark") : beam(along, y >> 3);
        else if (y === 4 || y >= TOP - 1 || y === 18) col = beam(along >> 2, y);
        else if (nearOpening(side, along, y)) col = c("trim.cream");
        else if (layer === 0) continue; // recessed plank panels between the frame
        else col = plank(along, y, layer);
        put(x, y, z, col);
      }
    }
  // Plinth skirt one voxel proud of the walls, mossy at the foot.
  for (let z = D0 - 1; z <= D1 + 1; z++)
    for (let x = W0 - 1; x <= W1 + 1; x++) {
      if (x >= W0 && x <= W1 && z >= D0 && z <= D1) continue;
      const along = x + z;
      const inDoor = z === D1 + 1 && x >= -6 && x <= 5;
      if (inDoor) continue;
      for (let y = 1; y <= 2; y++) lower.set(x, y, z, y === 1 && h(x, 0, z, 71) < 0.35 ? c("stone.moss") : stone(along, y, 3));
    }
  // Window sills and flower boxes (outside).
  for (const o of OPENINGS) {
    if (o.kind !== "window") continue;
    for (let a = o.a0 - 1; a <= o.a1 + 1; a++) {
      for (const layer of [0, -1]) {
        const [x, z] = sidePos(o.side, a, layer);
        put(x, o.y0 - 1, z, c("trim.cream"));
      }
      if (o.side === "front") continue;
      for (const layer of [-1, -2]) {
        const [x, z] = sidePos(o.side, a, layer);
        put(x, o.y0 - 3, z, c("plank.dark"));
        put(x, o.y0 - 2, z, c(layer === -2 ? "plank.mid" : "soil.tilled_dark"));
      }
      const [fx, fz] = sidePos(o.side, a, -2);
      const r = h(a, o.y0, 0, 81);
      const flower = r < 0.3 ? "flower.pink" : r < 0.5 ? "flower.yellow" : r < 0.62 ? "flower.white" : "bush.light";
      put(fx, o.y0 - 1, fz, c(flower));
      if (r < 0.62 && h(a, 1, 0, 82) < 0.5) put(fx, o.y0, fz, c("bush.mid"));
      const [lx, lz] = sidePos(o.side, a, -3);
      if (h(a, 2, 0, 83) < 0.35) put(lx, o.y0 - 2, lz, c("bush.dark"));
    }
  }
  // Door: lintel, open plank leaf swung inward against the left jamb, stone step.
  for (let x = -7; x <= 6; x++) for (const z of [D1, D1 - 1, D1 - 2]) put(x, 26, z, c("beam.dark"));
  for (let z = D1 - T - 11; z <= D1 - T; z++)
    for (let y = 1; y <= 25; y++) {
      const strap = y === 5 || y === 20;
      put(-7, y, z, strap && z > D1 - T - 9 ? c("iron.mid") : (z + 40) % 4 === 0 ? c("plank.dark") : c("plank.mid"));
    }
  put(-8, 13, D1 - T - 9, c("iron.light"));
  for (let x = -8; x <= 7; x++) for (let z = D1 + 1; z <= D1 + 2; z++) lower.set(x, 0, z, c(h(x, 0, z, 91) < 0.5 ? "stone.light" : "stone.mid"));
  // Porch lantern on a bracket by the door.
  for (let z = D1 + 1; z <= D1 + 2; z++) {
    put(9, 22, z, c("iron.mid"));
    put(9, 17, z, c("iron.mid"));
    for (let y = 18; y <= 21; y++) put(9, y, z, c("lantern.glow"));
    put(8, 19, z, c("iron.light"));
    put(10, 19, z, c("iron.light"));
  }
  put(9, 23, D1 + 1, c("beam.dark"));

  // ---- hearth (inside, against the right wall) and chimney stack (outside)
  const xi1 = W1 - T; // last interior column
  for (let z = HEARTH.z0; z <= HEARTH.z1; z++)
    for (let x = xi1 - 5; x <= xi1; x++)
      for (let y = 1; y <= 15; y++) {
        const firebox = x <= xi1 - 2 && z >= HEARTH.z0 + 3 && z <= HEARTH.z1 - 3 && y <= 7;
        if (firebox) continue;
        put(x, y, z, x > xi1 - 2 && z >= HEARTH.z0 + 3 && z <= HEARTH.z1 - 3 && y <= 7 ? c("stone.deep") : stone(z, y, x));
      }
  for (let z = HEARTH.z0 - 1; z <= HEARTH.z1 + 1; z++) for (let x = xi1 - 6; x <= xi1; x++) put(x, 15, z, c("beam.mid"));
  for (let z = HEARTH.z0 + 3; z <= HEARTH.z1 - 3; z++)
    for (let x = xi1 - 4; x <= xi1 - 2; x++) {
      lower.set(x, 1, z, c((x + z) % 2 === 0 ? "lantern.glow" : "glass.glow"));
      if (z % 3 === 0) lower.set(x, 2, z, c("bark.dark"));
    }
  lower.box(xi1 - 4, 2, HEARTH.z0 + 4, xi1 - 2, 2, HEARTH.z0 + 4, c("bark.mid"));
  // A pot hanging in the hearth.
  lower.box(xi1 - 4, 4, -2, xi1 - 3, 5, -1, c("iron.mid"));
  for (let y = 0; y <= 56; y++)
    for (let z = -6; z <= 3; z++)
      for (let x = W1 + 1; x <= W1 + 5; x++) {
        const cap = y >= 54;
        const flue = y >= 50 && x >= W1 + 2 && x <= W1 + 4 && z >= -4 && z <= 1;
        if (flue && y === 56) continue;
        chimney.set(x, y, z, cap ? c("stone.dark") : flue && y >= 55 ? c("stone.deep") : stone(z + x, y, 5));
      }
  for (let z = -7; z <= 4; z++) for (let x = W1; x <= W1 + 6; x++) chimney.set(x, 54, z, c("stone.dark"));
  for (let z = -7; z <= 4; z++) for (let x = W1; x <= W1 + 6; x++) if (x === W1 || x === W1 + 6 || z === -7 || z === 4) chimney.set(x, 55, z, c("stone.dark"));

  // ---- furniture (lower part, levels split automatically)
  // Bed in the back-right corner.
  const bx0 = 8;
  const bx1 = 21;
  const bz0 = -34;
  const bz1 = -10;
  for (const [x, z] of [
    [bx0, bz0 + 1],
    [bx1, bz0 + 1],
    [bx0, bz1],
    [bx1, bz1],
  ] as [number, number][])
    for (let y = 1; y <= 2; y++) put(x, y, z, c("beam.dark"));
  for (let z = bz0 + 1; z <= bz1; z++) {
    put(bx0, 2, z, c("beam.mid"));
    put(bx1, 2, z, c("beam.mid"));
  }
  for (let z = bz0 + 1; z <= bz1; z++)
    for (let x = bx0 + 1; x <= bx1 - 1; x++) {
      put(x, 1, z, c("straw.dark"));
      put(x, 2, z, c(h(x, 2, z, 101) < 0.7 ? "straw.mid" : "straw.dark"));
    }
  for (let z = bz0 + 2; z <= bz0 + 5; z++) for (let x = bx0 + 3; x <= bx1 - 3; x++) put(x, 3, z, c("cloth.cream"));
  for (let z = bz1 - 10; z <= bz1; z++)
    for (let x = bx0; x <= bx1; x++) {
      const stripe = (z - bz1) % 4 === 0;
      put(x, 3, z, c(stripe ? "cloth.blue_light" : "cloth.blue"));
      if (x === bx0 || x === bx1) put(x === bx0 ? x - 1 : x + 1, 2, z, c(stripe ? "cloth.blue_light" : "cloth.blue"));
    }
  for (let x = bx0; x <= bx1; x++)
    for (let y = 1; y <= 9; y++) put(x, y, bz0, c(y === 9 || x === bx0 || x === bx1 ? "beam.dark" : "beam.mid"));
  // Table and stools on the left.
  const tx0 = -22;
  const tx1 = -12;
  const tz0 = 4;
  const tz1 = 14;
  for (let z = tz0; z <= tz1; z++)
    for (let x = tx0; x <= tx1; x++) {
      put(x, 10, z, c((x - tx0) % 4 === 3 ? "plank.mid" : "plank.light"));
      put(x, 9, z, -1);
    }
  for (const [x, z] of [
    [tx0 + 1, tz0 + 1],
    [tx1 - 1, tz0 + 1],
    [tx0 + 1, tz1 - 1],
    [tx1 - 1, tz1 - 1],
  ] as [number, number][])
    for (let y = 1; y <= 9; y++) put(x, y, z, c("beam.dark"));
  for (let x = -19; x <= -17; x++) for (let z = 7; z <= 9; z++) put(x, 11, z, c("plank.dark"));
  for (const [x, z] of [
    [-18, 8],
    [-19, 8],
    [-18, 7],
  ] as [number, number][])
    put(x, 12, z, c("berry.red"));
  put(-18, 12, 9, c("berry.shine"));
  put(-14, 11, 11, c("trim.cream"));
  put(-14, 12, 11, c("trim.cream"));
  put(-14, 13, 11, c("lantern.glow"));
  for (const [sx, sz] of [
    [-26, 7],
    [-17, 16],
  ] as [number, number][]) {
    for (let z = sz; z <= sz + 3; z++) for (let x = sx; x <= sx + 3; x++) put(x, 6, z, c("plank.mid"));
    for (const [dx, dz] of [
      [0, 0],
      [3, 0],
      [0, 3],
      [3, 3],
    ] as [number, number][])
      for (let y = 1; y <= 5; y++) put(sx + dx, y, sz + dz, c("beam.dark"));
  }
  // Shelf with jars on the back wall, left.
  const iz = D0 + T;
  for (let x = -27; x <= -16; x++) for (let z = iz; z <= iz + 2; z++) put(x, 11, z, c("plank.mid"));
  for (const [x, col, hgt] of [
    [-26, "glass.day", 3],
    [-24, "carrot.orange", 2],
    [-21, "berry.dark", 2],
    [-18, "glass.day", 3],
  ] as [number, string, number][])
    for (let y = 12; y < 12 + hgt; y++) for (let z = iz; z <= iz + 1; z++) put(x, y, z, c(y === 11 + hgt ? "plank.dark" : col));
  // Crate and barrel by the door, clear of the walk to the bed.
  for (let z = 22; z <= 29; z++)
    for (let x = 12; x <= 19; x++)
      for (let y = 1; y <= 7; y++) {
        const edge = [x === 12 || x === 19, y === 1 || y === 7, z === 22 || z === 29].filter(Boolean).length >= 2;
        put(x, y, z, c(edge ? "beam.dark" : (y + 40) % 3 === 0 ? "plank.dark" : "plank.mid"));
      }
  for (let y = 1; y <= 9; y++)
    for (let z = 28; z <= 34; z++)
      for (let x = 20; x <= 26; x++) {
        const dx = x - 23;
        const dz = z - 31;
        const r = y === 1 || y === 9 ? 2.6 : 3.3;
        if (dx * dx + dz * dz > r * r + 0.5) continue;
        put(x, y, z, c(y === 2 || y === 8 ? "iron.mid" : y === 9 ? "plank.dark" : (x + z) % 2 === 0 ? "plank.mid" : "plank.dark"));
      }

  // ---- gables and roof (cutaway: roof)
  for (let x = W0; x <= W1; x++) {
    const ridge = roofTop(x) - 3;
    for (let y = TOP + 1; y <= ridge; y++)
      for (const [z, layer] of [
        [D0, 0],
        [D0 + 1, 1],
        [D0 + 2, 2],
        [D1, 0],
        [D1 - 1, 1],
        [D1 - 2, 2],
      ] as [number, number][]) {
        const back = z < 0;
        const cx = x + 0.5;
        const cy = 44;
        const rr = Math.hypot(cx, y + 0.5 - cy);
        if (back && rr < 4.2) {
          if (layer === 1) roof.set(x, y, z, Math.abs(cx) < 1 || Math.abs(y + 0.5 - cy) < 1 ? c("beam.dark") : c("glass.glow"));
          continue;
        }
        if (back && rr < 5.4) {
          roof.set(x, y, z, c("trim.cream"));
          continue;
        }
        if (!back && Math.abs(cx) < 3 && y >= 40 && y <= 45) {
          roof.set(x, y, z, layer === 0 ? (y % 2 === 0 ? c("beam.dark") : -1) : c("beam.dark"));
          continue;
        }
        if (layer === 0 && (y === ridge || y === TOP + 1)) {
          roof.set(x, y, z, c("beam.dark"));
          continue;
        }
        const board = Math.floor((x - W0) / 3);
        roof.set(x, y, z, layer === 0 && (x - W0) % 3 === 2 ? c("plank.dark") : c(h(board, 0, layer, 111) < 0.5 ? "plank.light" : "plank.mid"));
      }
  }
  for (let x = -OVER_X; x <= OVER_X - 1; x++) {
    const top = roofTop(x);
    const d = Math.abs(x + 0.5);
    const course = Math.floor((OVER_X - d) / 3);
    for (let z = ROOF_Z0; z <= ROOF_Z1; z++) {
      if (x >= W1 + 1 && z >= -7 && z <= 4) continue; // chimney
      for (let y = top - 2; y <= top; y++) {
        let col: string;
        if (y === top - 2) col = "beam.dark";
        else if (z === ROOF_Z0 || z === ROOF_Z1) col = "roof.ridge";
        else if (d > OVER_X - 1.5) col = "roof.dark";
        else if ((OVER_X - d) % 3 < 1) col = "roof.dark";
        else {
          const seg = Math.floor((z + 60 + (course % 2) * 2) / 4);
          const r = h(course, seg, 0, 121);
          col = r < 0.58 ? "roof.mid" : r < 0.86 ? "roof.light" : "roof.dark";
        }
        roof.set(x, y, z, c(col));
      }
      if (d < 2) roof.set(x, top + 1, z, c("roof.ridge"));
    }
  }

  return {
    parts: [
      lower.part("shell", {}, JOINT),
      chimney.part("chimney", {}, JOINT),
      upper.part("walls_upper", { hints: { cutaway: "upper" } }, JOINT),
      roof.part("roof", { hints: { cutaway: "roof" } }, JOINT),
      { name: "hearth_light", at: [xi1 - 3, 5, -1.5], hints: { light: { color: "#ffae5a", intensity: 2.4, distance: 7 } } },
      { name: "porch_light", at: [9.5, 19.5, D1 + 3], hints: { light: { color: "#ffd37c", intensity: 1.2, distance: 5.5 } } },
    ],
    attachments: [
      { name: "door", at: [0, 0, 40] as V3, yaw: 0 },
      { name: "bed", at: [14.5, 3, -22] as V3, yaw: Math.PI },
      { name: "hearth", at: [xi1 - 7, 0, -1.5] as V3, yaw: -Math.PI / 2 },
    ],
  };
}

export default {
  assetId: "structure.cabin.small",
  version: 1,
  category: "structure",
  footprint: { width: 4, depth: 5 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline", notes: "Original modular cottage. Door +Z; cutaway groups walls_upper and roof." },
  build,
} satisfies AssetSource;
