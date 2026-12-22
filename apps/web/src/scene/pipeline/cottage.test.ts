// Plan 6, gate 1 for the cottage: the block template that replaces the cabin entity. Object boxes come
// from the asset catalog the way internal/world/blocknav.go's assetBox builds them, and walking, reach
// and sight follow blocknav.go, edit.go and sight.go. The cabin's 8 × 10 footprint is a literal here,
// because Task 8 deletes the cabin asset.
import { type AssetDefinition, parse } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import catalogJson from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import manifestJson from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { COTTAGE_MATERIALS, cottage } from "../../../../../assets/source/terrain/templates/cottage.ts";
import type { BlockTemplate, TemplateObject } from "../../../../../assets/source/terrain/templates/template.ts";

const BLOCK = 0.5;
/** structure.cabin.small's footprint: 8 blocks across x, 10 along z. */
const W = 8;
const D = 10;
/** dig and build_block reach (worlds/island/manifest.json), from the feet to the block's centre (edit.go blockInReach). */
const REACH_BLOCKS = 2.5 / BLOCK;
/** The eyes are 2.75 blocks above the feet (sight.go eyePositionAt). */
const EYE = 2.75;

const catalog = parse("AssetManifest", catalogJson);
const materials = parse("WorldManifest", manifestJson).blocks.materials;
function asset(id: string): AssetDefinition {
  const a = catalog.assets.find(d => d.assetId === id);
  if (!a) throw new Error(`${id} is not in the catalog`);
  return a;
}

type V3 = { x: number; y: number; z: number };
interface Box {
  min: V3;
  max: V3;
  blocking: boolean;
}
/** An object's block box: the catalog footprint, turned on odd quarter turns, from its place cell up ceil(top / 0.5 m) layers (blocknav.go assetBox). */
function objectBox(o: TemplateObject): Box {
  const a = asset(o.itemType);
  const [w, d] = o.rotation % 2 === 0 ? [a.footprint.width, a.footprint.depth] : [a.footprint.depth, a.footprint.width];
  const h = Math.max(1, Math.ceil(a.boundsMeters.max.y / BLOCK));
  return { min: { x: o.x, y: o.y, z: o.z }, max: { x: o.x + w - 1, y: o.y + h - 1, z: o.z + d - 1 }, blocking: a.blocksNavigation };
}
const inBox = (b: Box, x: number, y: number, z: number) => x >= b.min.x && x <= b.max.x && y >= b.min.y && y <= b.max.y && z >= b.min.z && z <= b.max.z;
function boxCells(b: Box): V3[] {
  const out: V3[] = [];
  for (let y = b.min.y; y <= b.max.y; y++) for (let z = b.min.z; z <= b.max.z; z++) for (let x = b.min.x; x <= b.max.x; x++) out.push({ x, y, z });
  return out;
}

/** The way each quarter turn faces: yaw r·π/2, so 0 faces +Z and 1 faces +X. */
const FACING: [number, number][] = [
  [0, 1],
  [1, 0],
  [0, -1],
  [-1, 0],
];
const N4: [number, number][] = [
  [0, -1],
  [1, 0],
  [0, 1],
  [-1, 0],
];

/** The cottage read back from its cells, on flat ground: below y 0 is ground, and blocking objects are obstacles. */
class Solid {
  readonly t: BlockTemplate;
  readonly boxes: Box[];
  readonly #cells = new Map<string, string>();
  constructor(t: BlockTemplate) {
    this.t = t;
    this.boxes = t.objects.map(objectBox);
    for (const c of t.cells) this.#cells.set(`${c.x},${c.y},${c.z}`, c.material);
  }
  material(x: number, y: number, z: number): string | undefined {
    return this.#cells.get(`${x},${y},${z}`);
  }
  solid(x: number, y: number, z: number): boolean {
    return y < 0 || this.#cells.has(`${x},${y},${z}`);
  }
  /** Solid, or inside a blocking object's box. */
  blocked(x: number, y: number, z: number): boolean {
    return this.solid(x, y, z) || this.boxes.some(b => b.blocking && inBox(b, x, y, z));
  }
  /** A creature's feet cell: a solid block below and the cell plus the three above clear (blocknav.go). */
  standable(x: number, y: number, z: number): boolean {
    if (!this.solid(x, y - 1, z)) return false;
    for (let k = 0; k < 4; k++) if (this.blocked(x, y + k, z)) return false;
    return true;
  }
  /** One above the column's highest cell, or 0 for an empty column. */
  top(x: number, z: number): number {
    let top = 0;
    for (const c of this.t.cells) if (c.x === x && c.z === z) top = Math.max(top, c.y + 1);
    return top;
  }
}

const wallColumn = (x: number, z: number) => x >= 0 && x < W && z >= 0 && z < D && (x === 0 || x === W - 1 || z === 0 || z === D - 1);
const inFootprint = (x: number, z: number) => x >= 0 && x < W && z >= 0 && z < D;
const corners: [number, number][] = [
  [0, 0],
  [W - 1, 0],
  [0, D - 1],
  [W - 1, D - 1],
];
/** The wall planes, each with its columns in order along the wall. */
const walls: { name: string; columns: [number, number][]; outward: [number, number] }[] = [
  { name: "−Z", columns: Array.from({ length: W }, (_, x): [number, number] => [x, 0]), outward: [0, -1] },
  { name: "+Z", columns: Array.from({ length: W }, (_, x): [number, number] => [x, D - 1]), outward: [0, 1] },
  { name: "−X", columns: Array.from({ length: D }, (_, z): [number, number] => [0, z]), outward: [-1, 0] },
  { name: "+X", columns: Array.from({ length: D }, (_, z): [number, number] => [W - 1, z]), outward: [1, 0] },
];

const t = cottage();
const s = new Solid(t);
const M = COTTAGE_MATERIALS;
const roofCells = t.cells.filter(c => c.material === M.roof);
/** The top plate's layer: the lowest layer at which every wall column is frame. */
const plate = (() => {
  for (let y = 1; y < t.size.h; y++) {
    let all = true;
    for (let z = 0; z < D; z++) for (let x = 0; x < W; x++) if (wallColumn(x, z) && s.material(x, y, z) !== M.frame) all = false;
    if (all) return y;
  }
  return -1;
})();
const door = t.objects.find(o => o.itemType === "furniture.door")!;
const windows = t.objects.filter(o => o.itemType === "furniture.window");

describe("cottage", () => {
  it("stands on the cabin's 8 × 10 footprint, its local origin at the footprint's min corner", () => {
    expect(t.id).toBe("cottage");
    expect({ w: t.size.w, d: t.size.d }).toEqual({ w: W, d: D });
    expect(t.size.h).toBe(Math.max(...t.cells.map(c => c.y + 1)));
    // Below the roof, the cottage fills the footprint exactly: plinth and floor at y 0, walls above.
    const low = t.cells.filter(c => c.y <= plate);
    expect(Math.min(...low.map(c => c.x))).toBe(0);
    expect(Math.max(...low.map(c => c.x))).toBe(W - 1);
    expect(Math.min(...low.map(c => c.z))).toBe(0);
    expect(Math.max(...low.map(c => c.z))).toBe(D - 1);
    for (let z = 0; z < D; z++) for (let x = 0; x < W; x++) expect(s.solid(x, 0, z), `floor ${x},${z}`).toBe(true);
  });

  it("places every cell once on an integer cell, so every block normal is axis-aligned", () => {
    const seen = new Set<string>();
    for (const c of t.cells) {
      const at = `cell ${c.x},${c.y},${c.z}`;
      expect([c.x, c.y, c.z].every(Number.isInteger), at).toBe(true);
      // Inside the footprint and its one-block overhang ring.
      expect(c.x >= -1 && c.x <= W && c.z >= -1 && c.z <= D && c.y >= 0 && c.y < t.size.h, at).toBe(true);
      expect(seen.has(`${c.x},${c.y},${c.z}`), at).toBe(false);
      seen.add(`${c.x},${c.y},${c.z}`);
    }
    for (const o of t.objects) expect([o.x, o.y, o.z].every(Number.isInteger), o.itemType).toBe(true);
  });

  it("rests every cell on the ground through other cells, so nothing floats", () => {
    const queue = t.cells.filter(c => c.y === 0).map(c => ({ ...c }));
    const held = new Set(queue.map(c => `${c.x},${c.y},${c.z}`));
    while (queue.length > 0) {
      const c = queue.pop()!;
      for (const [dx, dy, dz] of [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]] as const) {
        const k = `${c.x + dx},${c.y + dy},${c.z + dz}`;
        const m = s.material(c.x + dx, c.y + dy, c.z + dz);
        if (m !== undefined && !held.has(k)) {
          held.add(k);
          queue.push({ x: c.x + dx, y: c.y + dy, z: c.z + dz, material: m });
        }
      }
    }
    expect(t.cells.filter(c => !held.has(`${c.x},${c.y},${c.z}`))).toEqual([]);
  });

  it("builds from existing building materials the creature can dig and put back, the roof apart from the walls", () => {
    const used = new Set(t.cells.map(c => c.material));
    expect(new Set(Object.values(M))).toEqual(used);
    for (const m of used) {
      const def = materials.find(d => d.slug === m);
      expect(def, m).toBeDefined();
      expect([def!.category, def!.diggable, def!.placeable, def!.yields], m).toEqual(["building", true, true, `block.${m}`]);
    }
    const walls = new Set(t.cells.filter(c => wallColumn(c.x, c.z) && c.y <= plate).map(c => c.material));
    expect(walls.has(M.roof)).toBe(false);
    expect(roofCells.length).toBeGreaterThan(0);
  });

  it("raises corner posts the full wall height at all four corners", () => {
    expect(plate).toBeGreaterThan(0);
    for (const [x, z] of corners) {
      expect(s.material(x, 0, z), `corner ${x},${z} plinth`).toBe(M.plinth);
      for (let y = 1; y <= plate; y++) expect(s.material(x, y, z), `corner ${x},${z} y ${y}`).toBe(M.frame);
    }
  });

  it("runs a top plate round the whole perimeter at the wall top", () => {
    for (let z = 0; z < D; z++)
      for (let x = 0; x < W; x++) {
        if (!wallColumn(x, z)) continue;
        expect(s.material(x, plate, z), `plate ${x},${z}`).toBe(M.frame);
        // The wall stops at the plate: above it stand only the gables and the roof.
        for (let y = plate + 1; y < t.size.h; y++) {
          const m = s.material(x, y, z);
          if (m !== undefined) expect([M.gable, M.roof], `${x},${y},${z}`).toContain(m);
        }
      }
  });

  it("stands its walls at least 7 blocks above the floor, closed but for the door and windows", () => {
    expect(plate - 1).toBeGreaterThanOrEqual(7);
    const openings = [door, ...windows].map(objectBox);
    for (let z = 0; z < D; z++)
      for (let x = 0; x < W; x++) {
        if (!wallColumn(x, z)) continue;
        for (let y = 0; y < plate; y++) {
          const open = openings.some(b => inBox(b, x, y, z));
          expect(s.solid(x, y, z), `wall ${x},${y},${z}`).toBe(!open);
        }
      }
  });

  it("keeps wall panels between posts at most 8 wide", () => {
    // A post is a wall column of frame from the floor to the plate.
    const post = (x: number, z: number) => {
      for (let y = 1; y <= plate; y++) if (s.material(x, y, z) !== M.frame) return false;
      return true;
    };
    for (const w of walls) {
      const posts = w.columns.flatMap(([x, z], i) => (post(x, z) ? [i] : []));
      expect(posts[0], w.name).toBe(0);
      expect(posts.at(-1), w.name).toBe(w.columns.length - 1);
      for (let i = 1; i < posts.length; i++) expect(posts[i]! - posts[i - 1]! - 1, `${w.name} panel after column ${posts[i - 1]}`).toBeLessThanOrEqual(8);
    }
  });

  it("steps its roof one block in and up per row, overhanging the walls by exactly one block on all four sides", () => {
    // The roof reaches exactly one block past the walls on every side.
    expect(Math.min(...roofCells.map(c => c.x))).toBe(-1);
    expect(Math.max(...roofCells.map(c => c.x))).toBe(W);
    expect(Math.min(...roofCells.map(c => c.z))).toBe(-1);
    expect(Math.max(...roofCells.map(c => c.z))).toBe(D);
    // Outside the footprint there is only roof, above the top plate, with open air under it down to the ground.
    for (const c of t.cells.filter(c => !inFootprint(c.x, c.z))) {
      expect(c.material, `${c.x},${c.y},${c.z}`).toBe(M.roof);
      expect(c.y, `${c.x},${c.y},${c.z}`).toBeGreaterThan(plate);
      for (let y = 0; y <= plate; y++) expect(s.solid(c.x, y, c.z), `under ${c.x},${c.y},${c.z}`).toBe(false);
    }
    // Rows: one per layer, each running the cottage's whole length, each one block in from the row below on both slopes.
    const layers = [...new Set(roofCells.map(c => c.y))].sort((a, b) => a - b);
    expect(layers[0]).toBe(plate + 1);
    for (const [i, y] of layers.entries()) {
      if (i > 0) expect(y, "rows rise one block at a time").toBe(layers[i - 1]! + 1);
      const row = roofCells.filter(c => c.y === y);
      for (let x = -1; x <= W; x++) expect(row.filter(c => c.x === x).map(c => c.z).sort((a, b) => a - b), `row ${i} at x ${x}`).toEqual(row.filter(c => c.x === 0).map(c => c.z).sort((a, b) => a - b));
      const zs = row.map(c => c.z);
      expect(Math.min(...zs), `row ${i} front edge`).toBe(-1 + i);
      expect(Math.max(...zs), `row ${i} back edge`).toBe(D - i);
    }
    // The top surface climbs one block per block in from each eave.
    for (let x = -1; x <= W; x++)
      for (let z = -1; z < D; z++) {
        const [a, b] = [s.top(x, z), s.top(x, z + 1)];
        expect(Math.abs(a - b), `top ${x},${z}`).toBeLessThanOrEqual(1);
        if (z + 1 <= (D - 1) / 2) expect(b - a, `front slope ${x},${z}`).toBe(1);
      }
    // The roof covers every column of the footprint.
    for (let z = 0; z < D; z++) for (let x = 0; x < W; x++) expect(roofCells.some(c => c.x === x && c.z === z && c.y > plate), `roof over ${x},${z}`).toBe(true);
  });

  it("lays each roof slope in whole 3-row courses, the depth of a 6 × 3 roof brush", () => {
    // Rows per slope, eave to ridge: the 6 × 1 × 3 roof brushes of the study's INDEX.csv repeat every 3 rows along the slope.
    const rows = new Set(roofCells.map(c => c.y)).size;
    expect(rows % 3).toBe(0);
    // Both slopes share the ridge row; each counts every row.
    const front = new Set(roofCells.filter(c => c.z <= (D - 1) / 2).map(c => c.y)).size;
    const back = new Set(roofCells.filter(c => c.z >= (D - 1) / 2).map(c => c.y)).size;
    expect([front % 3, back % 3]).toEqual([0, 0]);
  });

  it("opens a doorway in the −Z wall as wide as the creature, 6 high and clear from floor to lintel", () => {
    const creature = asset("creature.prototype");
    const b = objectBox(door);
    const [gw, gh] = [b.max.x - b.min.x + 1, b.max.y - b.min.y + 1];
    expect(gw).toBe(creature.footprint.width);
    expect(gw).toBe(2);
    expect(gh).toBe(6);
    expect([b.min.z, b.max.z]).toEqual([0, 0]);
    // The floor and the threshold under it, the lintel over it, and solid jambs on either side.
    expect(b.min.y).toBe(1);
    for (let x = b.min.x; x <= b.max.x; x++) {
      expect(s.solid(x, 0, 0), `threshold ${x}`).toBe(true);
      for (let y = b.min.y; y <= b.max.y; y++) expect(s.solid(x, y, 0), `doorway ${x},${y}`).toBe(false);
      expect(s.solid(x, b.max.y + 1, 0), `lintel ${x}`).toBe(true);
    }
    for (let y = b.min.y; y <= b.max.y; y++) for (const x of [b.min.x - 1, b.max.x + 1]) expect(s.solid(x, y, 0), `jamb ${x},${y}`).toBe(true);
  });

  it("makes the door 1.2–1.4 creature heights", () => {
    const h = (a: AssetDefinition) => a.boundsMeters.max.y - a.boundsMeters.min.y;
    const r = h(asset("furniture.door")) / h(asset("creature.prototype"));
    expect(r).toBeGreaterThanOrEqual(1.2);
    expect(r).toBeLessThanOrEqual(1.4);
  });

  it("sets each window in a wall gap the size of its box, on a solid sill", () => {
    expect(windows.length).toBeGreaterThan(0);
    for (const o of windows) {
      const b = objectBox(o);
      const at = `window ${o.x},${o.y},${o.z}`;
      // In one wall plane, one block deep.
      const cells = boxCells(b);
      expect(cells.every(c => wallColumn(c.x, c.z)), at).toBe(true);
      expect(b.min.x === b.max.x || b.min.z === b.max.z, at).toBe(true);
      for (const c of cells) {
        expect(s.solid(c.x, c.y, c.z), `${at} gap ${c.x},${c.y},${c.z}`).toBe(false);
        if (c.y === b.min.y) expect(s.solid(c.x, c.y - 1, c.z), `${at} sill`).toBe(true);
        if (c.y === b.max.y) expect(s.solid(c.x, c.y + 1, c.z), `${at} lintel`).toBe(true);
      }
      // The gap is the box: the wall closes round it along the wall.
      const along: [number, number] = b.min.x === b.max.x ? [0, 1] : [1, 0];
      for (let y = b.min.y; y <= b.max.y; y++) {
        expect(s.solid(b.min.x - along[0], y, b.min.z - along[1]), `${at} jamb`).toBe(true);
        expect(s.solid(b.max.x + along[0], y, b.max.z + along[1]), `${at} jamb`).toBe(true);
      }
    }
  });

  it("lists its objects in the fixed opening order: the door, the windows by x then z, the bed, the table, the lantern", () => {
    const sorted = [...windows].sort((a, b) => a.x - b.x || a.z - b.z);
    expect(t.objects).toEqual([door, ...sorted, ...["furniture.bed", "furniture.table", "furniture.lantern"].map(id => t.objects.find(o => o.itemType === id)!)]);
    expect(t.objects.map(o => o.itemType)).toEqual(["furniture.door", ...windows.map(() => "furniture.window"), "furniture.bed", "furniture.table", "furniture.lantern"]);
  });

  it("puts every object in air on a solid floor, inside the walls and clear of every other object", () => {
    for (const [i, o] of t.objects.entries()) {
      const b = objectBox(o);
      for (const c of boxCells(b)) {
        expect(s.solid(c.x, c.y, c.z), `${o.itemType} ${c.x},${c.y},${c.z}`).toBe(false);
        expect(inFootprint(c.x, c.z), `${o.itemType} ${c.x},${c.z}`).toBe(true);
        if (c.y === b.min.y) expect(s.material(c.x, c.y - 1, c.z), `${o.itemType} floor under ${c.x},${c.z}`).toBeDefined();
        for (const [j, p] of t.objects.entries()) if (j !== i) expect(inBox(objectBox(p), c.x, c.y, c.z), `${o.itemType} and ${p.itemType}`).toBe(false);
      }
    }
  });

  it("turns the door and the windows to face out, and the bed's head to a wall", () => {
    // The door's ring pull and the window's exterior sill face +Z at rotation 0 (their asset sources).
    for (const o of [door, ...windows]) {
      const b = objectBox(o);
      const w = walls.find(w => w.columns.some(([x, z]) => x === b.min.x && z === b.min.z) && w.columns.some(([x, z]) => x === b.max.x && z === b.max.z))!;
      expect(FACING[o.rotation], `${o.itemType} at ${o.x},${o.z}`).toEqual(w.outward);
    }
    // The bed's headboard is at −Z at rotation 0: its head end lies against the wall behind it.
    const bed = t.objects.find(o => o.itemType === "furniture.bed")!;
    const b = objectBox(bed);
    const [hx, hz] = FACING[bed.rotation]!.map(v => -v) as [number, number];
    for (const c of boxCells(b).filter(c => c.y === b.min.y)) {
      const [nx, nz] = [c.x + hx, c.z + hz];
      if (!inBox(b, nx, c.y, nz)) expect(wallColumn(nx, nz) && s.solid(nx, c.y, nz), `bed head ${nx},${nz}`).toBe(true);
    }
  });

  it("walks from outside the doorway to the bed with four clear body cells per step", () => {
    const db = objectBox(door);
    const bed = objectBox(t.objects.find(o => o.itemType === "furniture.bed")!);
    const key = (x: number, y: number, z: number) => `${x},${y},${z}`;
    const queue: [number, number, number][] = [];
    const seen = new Set<string>();
    for (let x = db.min.x; x <= db.max.x; x++) {
      expect(s.standable(x, 0, -1), `outside the doorway ${x}`).toBe(true);
      queue.push([x, 0, -1]);
      seen.add(key(x, 0, -1));
    }
    let reached = false;
    let throughDoor = false;
    while (queue.length > 0) {
      const [x, y, z] = queue.shift()!;
      if (inBox(db, x, y, z)) throughDoor = true;
      if (N4.some(([dx, dz]) => inBox(bed, x + dx, bed.min.y, z + dz)) && y === bed.min.y) reached = true;
      for (const [dx, dz] of N4)
        for (const dy of [-1, 0, 1]) {
          const [nx, ny, nz] = [x + dx, y + dy, z + dz];
          // The cottage and its eaves only: the walk may not go round.
          if (nx < -1 || nx > W || nz < -1 || nz > D || seen.has(key(nx, ny, nz)) || !s.standable(nx, ny, nz)) continue;
          // A step up needs the lower cell's fifth body cell clear; a step down, the same of the cell below (blocknav.go clearAbove).
          if (dy === 1 && s.blocked(x, y + 4, z)) continue;
          if (dy === -1 && s.blocked(nx, ny + 4, nz)) continue;
          seen.add(key(nx, ny, nz));
          queue.push([nx, ny, nz]);
        }
    }
    expect(throughDoor).toBe(true);
    expect(reached).toBe(true);
  });

  describe("roof repair trip", () => {
    /** Whether the eyes see solid cell c: an exposed face turned to the eyes, and air all the way from its centre to them (sight.go lineOfSight). */
    function sees(eye: V3, c: V3): boolean {
      for (const [nx, ny, nz] of [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]] as const) {
        if (s.solid(c.x + nx, c.y + ny, c.z + nz)) continue;
        const face = { x: c.x + 0.5 + nx / 2, y: c.y + 0.5 + ny / 2, z: c.z + 0.5 + nz / 2 };
        if ((eye.x - face.x) * nx + (eye.y - face.y) * ny + (eye.z - face.z) * nz <= 0) continue;
        // Sample the segment finely; a sample on a cell boundary needs every cell it touches clear.
        const steps = 512;
        let clear = true;
        for (let i = 1; i <= steps && clear; i++) {
          const p = [face.x + ((eye.x - face.x) * i) / steps, face.y + ((eye.y - face.y) * i) / steps, face.z + ((eye.z - face.z) * i) / steps];
          const spans = p.map(v => (Math.abs(v - Math.round(v)) < 1e-9 ? [Math.round(v) - 1, Math.round(v)] : [Math.floor(v)]));
          for (const x of spans[0]!) for (const y of spans[1]!) for (const z of spans[2]!) if (!(x === c.x && y === c.y && z === c.z) && s.solid(x, y, z)) clear = false;
        }
        if (clear) return true;
      }
      return false;
    }
    /** Eave blocks: roof in the overhang ring, with air directly below. */
    const eaves = roofCells.filter(c => !inFootprint(c.x, c.z) && !s.solid(c.x, c.y - 1, c.z));

    /**
     * Ladder lines on the outer walls: a column under the overhang beside a wall column, its rungs from the
     * ground to the highest cell with four clear body cells under the eave, each mounted on a solid wall block
     * (internal/world/ladder.go), and from that top rung an eave block in reach and in sight.
     */
    function ladderLines(): { ladder: [number, number]; mount: [number, number]; top: number; eave: V3 }[] {
      const lines: { ladder: [number, number]; mount: [number, number]; top: number; eave: V3 }[] = [];
      for (let lz = -1; lz <= D; lz++)
        for (let lx = -1; lx <= W; lx++) {
          if (inFootprint(lx, lz)) continue;
          const over = roofCells.filter(c => c.x === lx && c.z === lz).map(c => c.y);
          if (over.length === 0) continue;
          const ceiling = Math.min(...over);
          const top = ceiling - 4;
          if (top < 0) continue;
          // Every rung has four clear body cells; the rung above the top would not.
          let ok = true;
          for (let y = 0; y <= top; y++) for (let k = 0; k < 4; k++) if (s.blocked(lx, y + k, lz)) ok = false;
          if (!ok || !s.blocked(lx, top + 4, lz)) continue;
          for (const [dx, dz] of N4) {
            const [mx, mz] = [lx + dx, lz + dz];
            if (!wallColumn(mx, mz)) continue;
            let mounted = true;
            for (let y = 0; y <= top; y++) if (!s.solid(mx, y, mz)) mounted = false;
            if (!mounted) continue;
            const feet = { x: lx + 0.5, y: top, z: lz + 0.5 };
            const eye = { ...feet, y: top + EYE };
            const eave = eaves.find(e => Math.hypot(e.x + 0.5 - feet.x, e.y + 0.5 - feet.y, e.z + 0.5 - feet.z) <= REACH_BLOCKS && sees(eye, e));
            if (eave) lines.push({ ladder: [lx, lz], mount: [mx, mz], top, eave: { x: eave.x, y: eave.y, z: eave.z } });
          }
        }
      return lines;
    }

    it("has an outer wall with a ladder line to the highest cell with four clear body cells under the overhang, an eave block within 2.5 m and in sight", () => {
      expect(eaves.length).toBeGreaterThan(0);
      const lines = ladderLines();
      expect(lines.length).toBeGreaterThan(0);
      // The front wall offers one, beside the doorway that faces spawn.
      expect(lines.some(l => l.ladder[1] === -1)).toBe(true);
    });
  });
});
