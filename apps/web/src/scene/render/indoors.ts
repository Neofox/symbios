import type { BlockMaterial, BlockVolumeSpec, Vec3 } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";
import type { CameraView } from "./camera.ts";

/**
 * Which blocks hide a creature that is under a roof. Whole block cells only, and no drawing: cutaway.ts
 * draws what this finds.
 *
 * - **A room** is the free space around the creature that has blocks over it and walls on three sides at
 *   least. A doorway and a window are part of the wall that they are in. Its lid comes off in one flat cut,
 *   at the lowest part of its roof, with everything over it and the eaves. The walls go that the camera
 *   looks at from behind, down to the floor, and so does another room that lies in between. Everything else
 *   stays, so a cut always runs along a wall, a corner or a layer of blocks. An eye in the room sees it whole.
 * - **Under rock**, or under a roof without walls, only the blocks go that stand between the eye and the
 *   creature: a hole as wide as the creature needs.
 * - Nothing changes in a doorway, a wall that the camera looks along keeps the state it has, and it takes a
 *   moment outside before a room closes. So nothing flickers.
 *
 * Coordinates are blocks: `x`, `y` and `z` are cells, and a point between them is a fraction.
 */

/** What fills a cell. */
const FREE = 0, WATER = 1, EARTH = 2, BUILT = 3;

/** +x, −x, +z, −z: the ways a wall can lie from a room. Two that follow each other are opposite. */
const SIDES = [[1, 0], [-1, 0], [0, 1], [0, -1]] as const;
const AROUND = [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [1, -1], [-1, 1], [-1, -1]] as const;

/** How far a room's walls may be from any place in it, and how far it is followed from the creature. */
const REACH = 14, FAR = 18;
/** A room with more columns than this is a cavern or a hall under a hill. */
const MOST_COLUMNS = 420;
/** Free layers that a creature needs, so the lowest that a roof can be over its feet. */
const BODY = 4;
/** Walls higher than this over the feet are cut there. */
const HIGHEST = 9;
/** A wall is at most this thick, a doorway or a window at most this wide. */
const THICK = 3, GAP = 3;
/** Columns that eaves reach past the walls. */
const EAVES = 3;
/** Layers of earth over a room that are a roof, and not a hill. */
const THIN = 4;
/** Rooms in front of the creature's that open with it at most. */
const ROOMS = 3;

/** How far past a wall's plane the eye is, as a share of its way to the creature: from the first the wall opens, and before the second it closes. */
const OPENS = 0.1, CLOSES = 0.03;
/** Layers over the cut from which the eye is out of a room whose walls all stand, and under which it is in it. */
const ABOVE = 0.6, BELOW = 0.1;
/** Seconds in another place, or with nothing in the way, before all closes. */
const LEAVES = 0.25;
/** Half the width of a hole at the creature: through rock, and through another house in front of its room. In blocks. */
const HOLE = 3.6, PEEP = 2;
/** Where on its body it is looked for: how far to the side as the eye sees it, and how far over the feet. In blocks. */
const BODY_POINTS = [[0, 0.8], [0, 1.8], [0, 2.6], [-0.9, 0.6], [0.9, 0.6], [-0.9, 1.8], [0.9, 1.8]] as const;
/** Seconds between two looks at what stands in the way, while something moves. */
const LOOKS = 0.08;

export interface Point { x: number; y: number; z: number }

/** The blocks of the world, asked by cell. A cell also has one number, its key. */
export class Cells {
  readonly volume: BlockVolumeSpec;
  readonly #ground: Ground;
  readonly #kinds: Uint8Array;

  constructor(ground: Ground, materials: readonly Pick<BlockMaterial, "category">[]) {
    this.#ground = ground;
    this.volume = ground.store.volume;
    this.#kinds = Uint8Array.from(materials, ({ category }) => (category === "air" ? FREE : category === "fluid" ? WATER : category === "building" ? BUILT : EARTH));
  }

  kind(x: number, y: number, z: number): number {
    const { size } = this.volume, { store } = this.#ground;
    if (y < 0) return EARTH;
    if (x < 0 || z < 0 || x >= size.x || y >= size.y || z >= size.z) return FREE;
    const c = store.chunk(store.chunkIndex(x >> 4, y >> 4, z >> 4));
    return this.#kinds[c.cells === undefined ? c.uniform! : c.cells[(x & 15) | ((z & 15) << 4) | ((y & 15) << 8)]!]!;
  }

  solid(x: number, y: number, z: number): boolean {
    return this.kind(x, y, z) >= EARTH;
  }

  /** The number of its material, or −1 out of the volume. */
  material(x: number, y: number, z: number): number {
    return this.#ground.store.contains({ x, y, z }) ? this.#ground.store.materialAt({ x, y, z }) : -1;
  }

  /** The highest solid cell of a column, or −1. */
  top(x: number, z: number): number {
    const { size } = this.volume;
    if (x < 0 || z < 0 || x >= size.x || z >= size.z) return -1;
    return this.#ground.exteriorColumns(x >> 4, z >> 4)[(x & 15) + 16 * (z & 15)]!;
  }

  key(x: number, y: number, z: number): number {
    return x + this.volume.size.x * (z + this.volume.size.z * y);
  }

  cell(key: number): Point {
    const { x, z } = this.volume.size;
    return { x: key % x, y: Math.floor(key / (x * z)), z: Math.floor(key / x) % z };
  }

  /** From metres in the world to blocks. */
  from(p: Vec3): Point {
    const { origin: o, blockMeters: b } = this.volume;
    return { x: (p.x - o.x) / b, y: (p.y - o.y) / b, z: (p.z - o.z) / b };
  }
}

/** The part of a room's walls that lies in one plane. */
interface Wall {
  readonly side: number;
  /** The plane of its inner face. */
  readonly at: number;
  readonly cells: Set<number>;
}

export interface Room {
  /** The layer of the feet that it was looked at from, and the first layer that goes with its roof. */
  readonly floor: number;
  readonly top: number;
  readonly free: ReadonlySet<number>;
  /** The columns from which everything goes that is as high as `top`. */
  readonly lid: ReadonlySet<number>;
  /** By plane and side. */
  readonly walls: ReadonlyMap<number, Wall>;
  /** The posts between two walls, which go when both do. */
  readonly corners: readonly { readonly walls: readonly [number, number]; readonly cells: readonly number[] }[];
  /** Every cell of its walls and posts. They open as a whole or not at all. */
  readonly own: ReadonlySet<number>;
}

/** Finds the room of a cell. `fixtures` are the cells that doors and windows stand in. */
class Survey {
  readonly #c: Cells;
  readonly #fixtures: ReadonlySet<number>;
  readonly #walled = new Map<number, boolean>();
  readonly #openings = new Map<number, boolean>();
  #floor = 0;

  constructor(cells: Cells, fixtures: ReadonlySet<number>) {
    this.#c = cells;
    this.#fixtures = fixtures;
  }

  /** The room around the feet, "doorway" for a place in a wall, or nothing where there is no room. */
  room(x: number, y: number, z: number): Room | "doorway" | undefined {
    const c = this.#c;
    if (c.solid(x, y, z) || c.top(x, z) < y) return undefined;
    if (this.#opening(x, y, z)) return "doorway";
    this.#floor = y;
    if (!this.#inside(x, z)) return undefined;
    const free = this.#flood(x, y, z);
    const columns = new Map<number, Point>();
    for (const key of free) {
      const p = c.cell(key);
      if (p.y < y + BODY && p.y >= y - 1) columns.set(c.key(p.x, 0, p.z), p);
    }
    if (columns.size > MOST_COLUMNS) return undefined;
    // Where its roof begins over each column, and what it is.
    let lowest = y + HIGHEST, built = 0, roofs = 0;
    const thick: number[] = [];
    for (const p of columns.values()) {
      let over = p.y;
      const top = c.top(p.x, p.z);
      while (over <= top && !c.solid(p.x, over, p.z)) over++;
      if (over > top || over < y + BODY) continue;
      roofs++;
      lowest = Math.min(lowest, over);
      if (c.kind(p.x, over, p.z) === BUILT) built++;
      let layers = 0;
      for (let up = over; up <= top; up++) if (c.solid(p.x, up, p.z)) layers++;
      thick.push(layers);
    }
    if (!roofs) return undefined;
    const house = built * 2 >= roofs;
    if (!house && thick.sort((a, b) => a - b)[thick.length >> 1]! > THIN) return undefined;
    // An eave may hang lower than the roof is inside. It is all one cut.
    let top = lowest, lid = this.#lid(columns, top, house);
    while (top > y + BODY && this.#hangs(lid, columns, top - 1)) lid = this.#lid(columns, --top, house);
    for (const key of free) if (c.cell(key).y >= top) free.delete(key);
    return { floor: y, top, free, lid, ...this.#enclosure(free, top) };
  }

  /** Not free, as the doors and windows are not. */
  #shut(x: number, y: number, z: number): boolean {
    return this.#c.solid(x, y, z) || this.#fixtures.has(this.#c.key(x, y, z));
  }

  /**
   * Whether walls stand around a column, seen from the height of the creature: on three sides, so that a front may be
   * open. The way to a wall is under the same roof, so the ground under the eaves is outside, whatever stands near.
   */
  #inside(x: number, z: number): boolean {
    const key = this.#c.key(x, 0, z), known = this.#walled.get(key);
    if (known !== undefined) return known;
    let sides = 0;
    for (const [dx, dz] of SIDES) {
      for (let n = 1; n <= REACH; n++) {
        const at = [x + dx * n, z + dz * n] as const;
        if (this.#shut(at[0], this.#floor, at[1]) || this.#shut(at[0], this.#floor + 1, at[1]) || this.#shut(at[0], this.#floor + 2, at[1])) {
          sides++;
          break;
        }
        if (this.#c.top(...at) < this.#floor) break;
      }
    }
    const inside = sides >= 3;
    this.#walled.set(key, inside);
    return inside;
  }

  /** The solid cells on both sides of a free one along x or z, if they are no farther apart than a doorway. */
  #jambs(x: number, y: number, z: number, dx: number, dz: number): { width: number; at: (readonly [number, number])[] } | undefined {
    const at: (readonly [number, number])[] = [];
    let width = 1;
    for (const way of [1, -1]) {
      let k = 1;
      while (!this.#c.solid(x + dx * k * way, y, z + dz * k * way)) {
        if (++width > GAP) return undefined;
        k++;
      }
      at.push([x + dx * k * way, z + dz * k * way]);
    }
    return { width, at };
  }

  /** Whether a column is as high as the creature. A block that lies about is not. */
  #tall(x: number, z: number): boolean {
    for (let up = 0; up < BODY - 1; up++) if (!this.#c.solid(x, this.#floor + up, z)) return false;
    return true;
  }

  /** How many solid cells lie in a row along x or z, or more than THICK. */
  #row(x: number, y: number, z: number, dx: number, dz: number): number {
    let n = 1;
    for (const way of [1, -1]) for (let k = 1; n <= THICK && this.#c.solid(x + dx * k * way, y, z + dz * k * way); k++) n++;
    return n;
  }

  /**
   * Whether a free cell is an opening in a wall: a door or a window, or a hole with more space on both sides of it,
   * which leads into a room. The wall beside it is as thick as the hole is deep, unlike that of a narrow room.
   */
  #opening(x: number, y: number, z: number): boolean {
    const key = this.#c.key(x, y, z);
    let opening = this.#openings.get(key);
    if (opening === undefined) {
      const low = this.#floor;
      // It has a sill, or goes down to the floor.
      opening = this.#fixtures.has(key) || (this.#pierces(x, y, z) && (y === low || this.#c.solid(x, low, z) || this.#pierces(x, low, z)));
      this.#openings.set(key, opening);
    }
    return opening;
  }

  #pierces(x: number, y: number, z: number): boolean {
    for (const [dx, dz] of [SIDES[0], SIDES[2]]) {
      const here = this.#jambs(x, y, z, dx, dz);
      if (!here?.at.every(([jx, jz]) => this.#tall(jx, jz))) continue;
      // Through it, across the wall.
      let deep = 1, wider = 0, leads = false;
      for (const way of [1, -1]) for (let k = 1; k <= THICK; k++) {
        const at = [x + dz * k * way, z + dx * k * way] as const;
        if (this.#c.solid(at[0], y, at[1])) break;
        const next = this.#jambs(at[0], y, at[1], dx, dz);
        if (!next || next.width > here.width) {
          wider++;
          leads ||= this.#inside(at[0], at[1]);
          break;
        }
        deep++;
      }
      if (wider === 2 && leads && deep < THICK && here.at.some(([jx, jz]) => this.#row(jx, y, jz, dz, dx) === deep)) return true;
    }
    return false;
  }

  #flood(x: number, y: number, z: number): Set<number> {
    const c = this.#c, free = new Set([c.key(x, y, z)]);
    for (const key of free) {
      const p = c.cell(key);
      for (const [dx, dy, dz] of [[1, 0, 0], [-1, 0, 0], [0, 0, 1], [0, 0, -1], [0, 1, 0], [0, -1, 0]] as const) {
        const at = [p.x + dx, p.y + dy, p.z + dz] as const, next = c.key(...at);
        if (free.has(next) || Math.abs(at[0] - x) > FAR || Math.abs(at[2] - z) > FAR || at[1] < y - BODY || at[1] >= y + HIGHEST) continue;
        if (c.solid(...at) || c.top(at[0], at[2]) < at[1] || !this.#inside(at[0], at[2]) || this.#opening(...at)) continue;
        // A lower part of the floor belongs to the room. What is under the floor does not, nor a shaft.
        if (at[1] < y && (dy === 0 || ![1, 2, 3].some((down) => c.solid(at[0], y - down, at[2])))) continue;
        free.add(next);
      }
    }
    return free;
  }

  /** The room's columns, and past them those of its walls and its own eaves. */
  #lid(columns: ReadonlyMap<number, Point>, top: number, house: boolean): Set<number> {
    const c = this.#c, lid = new Set(columns.keys());
    const stands = (x: number, z: number) => this.#wall(x, top - 1, z) || this.#wall(x, this.#floor, z);
    const spread = (from: Iterable<number>, most: number, joins: (x: number, z: number) => boolean): void => {
      let edge = [...from];
      for (let far = 0; far < most; far++) {
        const next: number[] = [];
        for (const key of edge) {
          const { x, z } = c.cell(key);
          for (const [dx, dz] of AROUND) {
            const at = c.key(x + dx, 0, z + dz);
            if (lid.has(at) || !this.#roofs(x + dx, z + dz, top, house) || !joins(x + dx, z + dz)) continue;
            lid.add(at);
            next.push(at);
          }
        }
        edge = next;
      }
    };
    spread(lid, THICK, stands);
    // The eaves of the next house may touch these. They are its own where its wall is as near.
    const walls = new Set(lid);
    if (house) spread(walls, EAVES, (x, z) => !stands(x, z) && !this.#inside(x, z) && !AROUND.some(([dx, dz]) => !walls.has(c.key(x + dx, 0, z + dz)) && stands(x + dx, z + dz)));
    return lid;
  }

  #roofs(x: number, z: number, top: number, house: boolean): boolean {
    for (let y = this.#c.top(x, z); y >= top; y--) if (this.#c.kind(x, y, z) >= (house ? BUILT : EARTH)) return true;
    return false;
  }

  /** Whether an eave of this roof hangs in layer `y`, next to the columns of the lid. */
  #hangs(lid: ReadonlySet<number>, columns: ReadonlyMap<number, Point>, y: number): boolean {
    const c = this.#c;
    for (const key of lid) {
      const { x, z } = c.cell(key);
      for (const [dx, dz] of [[0, 0], ...SIDES] as const) {
        const at = [x + dx, z + dz] as const;
        if (columns.has(c.key(at[0], 0, at[1])) || c.kind(at[0], y, at[1]) !== BUILT || this.#shut(at[0], y - 1, at[1])) continue;
        if (!this.#opening(at[0], y - 1, at[1]) && !this.#inside(at[0], at[1])) return true;
      }
    }
    return false;
  }

  #enclosure(free: ReadonlySet<number>, top: number): Pick<Room, "walls" | "corners" | "own"> {
    const c = this.#c, walls = new Map<number, Wall>(), corners: { walls: [number, number]; cells: number[] }[] = [], own = new Set<number>();
    /** The layer from which a column is wall up to the cut. A table or a step of blocks is none. */
    const stands = new Map<number, number>();
    const from = (x: number, z: number): number => {
      const column = c.key(x, 0, z);
      let y = stands.get(column);
      if (y === undefined) {
        for (y = top; y > this.#floor - BODY && this.#wall(x, y - 1, z);) y--;
        stands.set(column, y);
      }
      return y;
    };
    for (const key of free) {
      const { x, y, z } = c.cell(key);
      const runs = SIDES.map(([dx, dz], side) => {
        if (free.has(c.key(x + dx, y, z + dz)) || y < from(x + dx, z + dz)) return undefined;
        const run = this.#thick(x, y, z, dx, dz);
        if (!run) return undefined;
        const at = dx ? (dx > 0 ? x + 1 : x) : dz > 0 ? z + 1 : z, plane = at * 4 + side;
        let wall = walls.get(plane);
        if (!wall) walls.set(plane, wall = { side, at, cells: new Set() });
        for (let k = 1; k <= run; k++) wall.cells.add(c.key(x + dx * k, y, z + dz * k));
        return { plane, run };
      });
      for (const a of [0, 1]) for (const b of [2, 3]) {
        const along = runs[a], across = runs[b];
        if (!along || !across) continue;
        const cells: number[] = [];
        for (let i = 1; i <= along.run; i++) for (let k = 1; k <= across.run; k++) {
          const at = [x + SIDES[a]![0] * i, y, z + SIDES[b]![1] * k] as const;
          if (this.#shut(...at)) cells.push(c.key(...at));
        }
        corners.push({ walls: [along.plane, across.plane], cells });
        for (const cell of cells) own.add(cell);
      }
    }
    for (const { cells } of walls.values()) for (const cell of cells) own.add(cell);
    return { walls, corners, own };
  }

  #wall(x: number, y: number, z: number): boolean {
    return this.#c.solid(x, y, z) || this.#opening(x, y, z);
  }

  /** How many cells of wall stand next to a free one, that way. Behind a built wall may be a bank of earth, which stays. */
  #thick(x: number, y: number, z: number, dx: number, dz: number): number {
    let run = 0, built = 0;
    while (run <= THICK && this.#wall(x + dx * (run + 1), y, z + dz * (run + 1))) {
      run++;
      if (built === run - 1 && this.#c.kind(x + dx * run, y, z + dz * run) !== EARTH) built++;
    }
    return run <= THICK ? run : built <= THICK ? built : 0;
  }
}

/** The room of the cell with these feet. */
export const roomAt = (cells: Cells, x: number, y: number, z: number, fixtures: ReadonlySet<number> = new Set()): Room | "doorway" | undefined =>
  new Survey(cells, fixtures).room(x, y, z);

/** Whether blocks hide a point from the eye. An eye in the rock looks out of it, and through water nothing opens: there would be a hole under it. */
export function hides(cells: Cells, eye: Point, point: Point, open: (key: number) => boolean): boolean {
  const far = Math.hypot(point.x - eye.x, point.y - eye.y, point.z - eye.z);
  let hidden = false, inside = true;
  for (let step = 0; step < far - 0.5; step += 0.25) {
    const t = step / far;
    const p = [Math.floor(eye.x + (point.x - eye.x) * t), Math.floor(eye.y + (point.y - eye.y) * t), Math.floor(eye.z + (point.z - eye.z) * t)] as const;
    const kind = cells.kind(...p);
    if (kind === WATER) return false;
    const solid = kind >= EARTH && !open(cells.key(...p));
    if (solid && !inside) hidden = true;
    inside = solid;
  }
  return hidden;
}

/**
 * The solid cells from layer `floor` up between the eye and a point, for `wide` blocks to each side at the
 * point and fewer nearer the eye, so that the hole looks as wide all the way.
 */
export function between(cells: Cells, eye: Point, point: Point, wide: number, floor: number, open: (key: number) => boolean): Set<number> {
  const way = { x: point.x - eye.x, y: point.y - eye.y, z: point.z - eye.z }, far = Math.hypot(way.x, way.y, way.z);
  const found = new Set<number>();
  for (let step = 0; step <= far; step++) {
    const s = step / far, half = Math.ceil(wide * s + 0.5);
    const [x, y, z] = [Math.floor(eye.x + way.x * s), Math.floor(eye.y + way.y * s), Math.floor(eye.z + way.z * s)];
    for (let dy = Math.max(-half, floor - y); dy <= half; dy++) for (let dz = -half; dz <= half; dz++) for (let dx = -half; dx <= half; dx++) {
      const p = [x + dx, y + dy, z + dz] as const, key = cells.key(...p);
      if (found.has(key) || !cells.solid(...p)) continue;
      const mid = { x: p[0] + 0.5 - eye.x, y: p[1] + 0.5 - eye.y, z: p[2] + 0.5 - eye.z };
      const t = (mid.x * way.x + mid.y * way.y + mid.z * way.z) / (far * far);
      if (t > 0 && t < 1 && Math.hypot(mid.x - way.x * t, mid.y - way.y * t, mid.z - way.z * t) <= wide * t + 0.5 && !open(key)) found.add(key);
    }
  }
  return found;
}

/** Whether a view is near enough to look into a house. It takes a farther view to give that up than to begin it. */
export function closeEnough({ height }: Pick<CameraView, "height">, followed: boolean, open: boolean): boolean {
  return height <= (followed ? 24 : 15) * (open ? 1.2 : 1);
}

/** Whether a creature that nobody follows is what the camera looks at: near the middle, by the size of the view. */
export function looksAt({ target, height }: Pick<CameraView, "target" | "height">, p: Vec3, open: boolean): boolean {
  return Math.hypot(p.x - target[0], p.y - target[1], p.z - target[2]) <= height * (open ? 0.5 : 0.4) + 1;
}

/** The feet of the creature that is watched, the eye, and the cells of the doors and windows, all in the world. */
export interface Sight {
  readonly feet: Vec3 | undefined;
  readonly eye: Vec3;
  fixtures(cells: Cells): ReadonlySet<number>;
}

const NONE: ReadonlySet<number> = new Set();

/** Follows a creature through the rooms that it goes into, and knows which cells are to be open for it. */
export class Indoors {
  #cells: Cells | undefined;
  /** The cell of the feet when its place was last looked up, or −1, and whether the blocks have changed since. */
  #at = -1;
  #stale = true;
  /** What it is in: a room, or something else that has a roof. */
  #room: Room | undefined;
  #covered = false;
  /** The same for a place without a room that it has just come to, until it has been there for a moment. */
  #next: { covered: boolean } | undefined;
  #waited = 0;
  /** Seconds since the last look at what hides it. */
  #since = Infinity;
  readonly #looked = { feet: { x: NaN, y: NaN, z: NaN }, eye: { x: NaN, y: NaN, z: NaN } };
  /** The walls that were open at the last look, by plane, and whether the roof was off. */
  readonly #walls = new Set<number>();
  #lifted = false;
  /** The rooms that are open. */
  #rooms: Room[] = [];
  /** The room of a free cell in front of the creature's own. */
  readonly #known = new Map<number, Room | undefined>();
  /** Such rooms that hide it, and the seconds since each was last in the way. */
  readonly #between = new Map<Room, number>();
  #fixtures = NONE;
  #hole = NONE;
  /** Seconds since the hole was last needed. */
  #unhidden = 0;
  #open = NONE;
  /** Goes up when other cells are open than before. */
  revision = 0;

  /** The cells to open: solid ones, and the free ones of doorways and windows. */
  get open(): ReadonlySet<number> {
    return this.#open;
  }

  /** The rooms that are open, the creature's own first. */
  get rooms(): readonly Room[] {
    return this.#rooms;
  }

  /** Whether a cell is in a part that is open, free or not: in an opened wall, or where the roof was. */
  covers(x: number, y: number, z: number): boolean {
    const c = this.#cells;
    if (!c || !this.#open.size) return false;
    return this.#open.has(c.key(x, y, z)) || (this.#lifted && this.#rooms.some((r) => y >= r.top && r.lid.has(c.key(x, 0, z))));
  }

  /** Takes the blocks as they are now. */
  ground(cells: Cells): void {
    this.#cells = cells;
    this.#at = -1;
    this.#stale = true;
    this.#since = Infinity;
    this.#known.clear();
    this.#between.clear();
  }

  /** Call once a frame, without a `sight` while nothing may open. Returns whether other cells are open now. */
  update(sight: Sight | undefined, seconds: number): boolean {
    const c = this.#cells;
    if (!c || !sight?.feet) return this.#close();
    const feet = c.from(sight.feet), x = Math.floor(feet.x), z = Math.floor(feet.z);
    let y = Math.floor(feet.y + 0.4);
    // In the middle of a step up its feet are in the block.
    if (c.solid(x, y, z)) y++;
    const at = c.key(x, y, z);
    if (at !== this.#at) {
      // It is in the same room, with its head under the cut.
      if (!this.#stale && this.#room?.free.has(at) && y + BODY <= this.#room.top) this.#next = undefined;
      else this.#arrive(c, x, y, z, sight);
      this.#at = at;
    }
    if (this.#next && (this.#waited += seconds) >= LEAVES) {
      this.#room = undefined;
      this.#covered = this.#next.covered;
      this.#next = undefined;
      this.#since = Infinity;
    }
    if (!this.#room && !this.#covered) return this.#clear();
    // On its way out of a room nothing else opens.
    if (this.#room && this.#next) return false;
    return this.#look(c, feet, c.from(sight.eye), y, seconds);
  }

  #arrive(c: Cells, x: number, y: number, z: number, sight: Sight): void {
    const roof = c.top(x, z) >= y;
    if (roof) this.#fixtures = sight.fixtures(c);
    const found = roof ? roomAt(c, x, y, z, this.#fixtures) : undefined;
    if (found === "doorway") {
      this.#next = undefined;
      return;
    }
    this.#stale = false;
    if (found) {
      this.#room = found;
      this.#next = undefined;
      this.#since = Infinity;
      this.#known.clear();
      this.#between.clear();
      for (const free of found.free) this.#known.set(free, found);
      return;
    }
    if (!this.#next) this.#waited = 0;
    this.#next = { covered: roof && !underEaves(c, x, y, z) };
  }

  /** Forgets where the creature is. */
  #close(): boolean {
    this.#at = -1;
    this.#stale = true;
    this.#room = this.#next = undefined;
    this.#covered = false;
    return this.#clear();
  }

  #clear(): boolean {
    this.#lifted = false;
    this.#walls.clear();
    this.#rooms = [];
    this.#between.clear();
    this.#hole = NONE;
    this.#since = Infinity;
    return this.#show(NONE);
  }

  #look(c: Cells, feet: Point, eye: Point, floor: number, seconds: number): boolean {
    this.#since += seconds;
    const moved = (["x", "y", "z"] as const).some((axis) => !(Math.abs(this.#looked.feet[axis] - feet[axis]) < 0.02 && Math.abs(this.#looked.eye[axis] - eye[axis]) < 0.02));
    const waits = this.#unhidden > 0 || [...this.#between.values()].some((since) => since > 0);
    if (this.#since < LOOKS || (this.#since !== Infinity && !moved && !waits)) return false;
    const passed = Math.min(this.#since, LOOKS);
    this.#since = 0;
    Object.assign(this.#looked, { feet, eye });
    const chest = { x: feet.x, y: feet.y + 1.8, z: feet.z }, open = new Set<number>();
    this.#rooms = [];
    if (this.#room) this.#openRooms(c, this.#room, eye, chest, open, passed);
    // What else stands in the way: rock, or another house. A room's own blocks stay as they are.
    const mine = (key: number): boolean => {
      if (open.has(key)) return true;
      const { x, y, z } = c.cell(key);
      return this.#rooms.some((r) => r.own.has(key) || (y >= r.top && r.lid.has(c.key(x, 0, z))));
    };
    const flat = Math.max(1e-3, Math.hypot(eye.x - feet.x, eye.z - feet.z)), right = { x: (eye.z - feet.z) / flat, z: (feet.x - eye.x) / flat };
    if (BODY_POINTS.some(([side, up]) => hides(c, eye, { x: feet.x + right.x * side, y: feet.y + up, z: feet.z + right.z * side }, mine))) {
      this.#hole = between(c, eye, chest, this.#room ? PEEP : HOLE, floor, mine);
      this.#unhidden = 0;
    } else if (this.#hole.size && (this.#unhidden += passed) >= LEAVES) {
      this.#hole = NONE;
      this.#unhidden = 0;
    }
    for (const key of this.#hole) open.add(key);
    return this.#show(open);
  }

  #openRooms(c: Cells, first: Room, eye: Point, chest: Point, open: Set<number>, seconds: number): void {
    const far = Math.max(1, Math.hypot(eye.x - chest.x, eye.y - chest.y, eye.z - chest.z)), crossed = [...new Set([chest, { ...chest, y: chest.y - 1.2 }].flatMap((from) => line(c, from, eye)))];
    for (const [room, since] of this.#between) if (since + seconds >= LEAVES || room === first) this.#between.delete(room);
      else this.#between.set(room, since + seconds);
    for (const key of crossed) {
      const { x, z } = c.cell(key), room = first.lid.has(c.key(x, 0, z)) ? first : this.#roomUnder(c, key) ?? this.#roomBeside(c, key);
      if (room && room !== first && (this.#between.has(room) || this.#between.size < ROOMS)) this.#between.set(room, 0);
    }
    this.#rooms = [first, ...this.#between.keys()];
    for (const room of this.#rooms) {
      // Those of a house in front stand in the way with their inner face as well.
      const through = new Set<number>();
      for (const [plane, { cells }] of room.walls) if (crossed.some((key) => cells.has(key))) through.add(plane);
      for (const { walls, cells } of room.corners) if (crossed.some((key) => cells.includes(key))) for (const plane of walls) through.add(plane);
      for (const [plane, { side, at, cells }] of room.walls) {
        const [dx, dz] = SIDES[side]!, past = (((dx ? eye.x : eye.z) - at) * (dx + dz)) / far;
        if (past > OPENS || through.has(plane)) this.#walls.add(plane);
        else if (past <= CLOSES) this.#walls.delete(plane);
        if (this.#walls.has(plane)) for (const key of cells) open.add(key);
      }
      for (const { walls: [a, b], cells } of room.corners) if (this.#walls.has(a) && this.#walls.has(b)) for (const key of cells) open.add(key);
    }
    // An eye that is in the room sees its ceiling.
    this.#lifted = open.size > 0 || eye.y > first.top + (this.#lifted ? BELOW : ABOVE);
    if (this.#lifted) for (const { top, lid } of this.#rooms) for (const column of lid) {
      const { x, z } = c.cell(column);
      for (let y = c.top(x, z); y >= top; y--) if (c.solid(x, y, z)) open.add(c.key(x, y, z));
    }
  }

  /** The room that a cell is in, or on the roof of. */
  #roomUnder(c: Cells, key: number): Room | undefined {
    if (this.#known.has(key)) return this.#known.get(key);
    const { x, y, z } = c.cell(key);
    let floor = y, room: Room | undefined;
    if (c.top(x, z) >= y) {
      while (y - floor < THIN && c.solid(x, floor, z)) floor--;
      while (y - floor < HIGHEST + THIN && !c.solid(x, floor - 1, z)) floor--;
      const at = c.key(x, floor, z), found = this.#known.has(at) ? this.#known.get(at) : roomAt(c, x, floor, z, this.#fixtures);
      if (found !== "doorway") room = found;
      for (const free of room?.free ?? []) this.#known.set(free, room);
    }
    this.#known.set(key, room);
    return room;
  }

  /** The room that a cell of an eave or of the corner of a house belongs to. */
  #roomBeside(c: Cells, key: number): Room | undefined {
    const { x, y, z } = c.cell(key);
    if (c.kind(x, y, z) !== BUILT) return undefined;
    for (let far = 1; far <= EAVES; far++) for (const [dx, dz] of AROUND) {
      const room = this.#roomUnder(c, c.key(x + dx * far, y, z + dz * far));
      if (room && (room.own.has(key) || (y >= room.top && room.lid.has(c.key(x, 0, z))))) return room;
    }
    return undefined;
  }

  #show(open: ReadonlySet<number>): boolean {
    if (open.size === this.#open.size && [...open].every((key) => this.#open.has(key))) return false;
    this.#open = open;
    this.revision++;
    return true;
  }
}

/** Whether a place with something over it is beside a house, with the open sky a step away. */
function underEaves(c: Cells, x: number, y: number, z: number): boolean {
  const beside = (dx: number, dz: number): boolean => {
    for (let n = 1; n <= EAVES; n++) for (let up = 0; up < BODY; up++) if (c.kind(x + dx * n, y + up, z + dz * n) === BUILT) return true;
    return false;
  };
  return SIDES.some(([dx, dz]) => [1, 2].some((n) => c.top(x + dx * n, z + dz * n) < y) && beside(-dx, -dz));
}

/** The cells on the way from a body to the eye, but for those that the body itself is in. */
function line(c: Cells, from: Point, to: Point): number[] {
  const far = Math.hypot(to.x - from.x, to.y - from.y, to.z - from.z), { size } = c.volume, out: number[] = [];
  for (let step = 1.25; step < far; step += 0.25) {
    const t = step / far, x = Math.floor(from.x + (to.x - from.x) * t), y = Math.floor(from.y + (to.y - from.y) * t), z = Math.floor(from.z + (to.z - from.z) * t);
    if (x < 0 || z < 0 || x >= size.x || y >= size.y || z >= size.z) break;
    const key = c.key(x, y, z);
    if (out.at(-1) !== key) out.push(key);
  }
  return out;
}
