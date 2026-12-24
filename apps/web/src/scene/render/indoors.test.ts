import type { Vec3 } from "@symbios/contracts";
import { describe, expect, it, vi } from "vitest";
import { cottage } from "../../../../../assets/source/terrain/templates/cottage.ts";
import { body, COTTAGE_AT, cottageFixture, editFixture, type Fixture, fixture, floor, type Setter } from "../blocks/test-fixture.ts";
import { Cells, closeEnough, Indoors, looksAt, roomAt, type Room } from "./indoors.ts";

/** Seconds of a frame that is longer than the time between two looks, and of one after which everything has settled. */
const FRAME = 0.1, LONG = 1;
const SIZE = { x: 48, y: 48, z: 48 };
/** The first free layer over the floor. */
const Y = 4;

const box = (set: Setter, slug: string, [x0, y0, z0]: number[], [x1, y1, z1]: number[]) => {
  for (let y = y0!; y <= y1!; y++) for (let z = z0!; z <= z1!; z++) for (let x = x0!; x <= x1!; x++) set(x, y, z, slug);
};
const world = (build: (set: Setter) => void, water: Parameters<typeof fixture>[1] = []): Fixture =>
  fixture((set) => { floor(set, SIZE); build(set); }, water, SIZE, { x: 0, y: 0, z: 0 });
/** Walls of `slug` from corner to corner, free inside, `high` layers and a flat roof over them that reaches `eaves` past the walls. */
const hut = (set: Setter, slug: string, [x0, z0]: number[], [x1, z1]: number[], high = 5, eaves = 1) => {
  box(set, slug, [x0!, Y, z0!], [x1!, Y + high - 1, z1!]);
  box(set, "air", [x0! + 1, Y, z0! + 1], [x1! - 1, Y + high - 1, z1! - 1]);
  box(set, "thatch", [x0! - eaves, Y + high, z0! - eaves], [x1! + eaves, Y + high, z1! + eaves]);
};

/** A viewer of a fixture. Places are in blocks, and the eye goes round what it looks at as the camera does. */
class Watch {
  readonly cells: Cells;
  readonly indoors = new Indoors();
  readonly fixtures = vi.fn((cells: Cells): ReadonlySet<number> => (void cells, this.doors));
  doors: ReadonlySet<number> = new Set();
  feet: number[] = [];
  constructor(f: Fixture) {
    this.cells = new Cells(f.ground, f.rules.materials);
    this.indoors.ground(this.cells);
  }
  metres([x, y, z]: number[]): Vec3 {
    const { origin: o, blockMeters: b } = this.cells.volume;
    return { x: o.x + x! * b, y: o.y + y! * b, z: o.z + z! * b };
  }
  /** `yaw` 0 looks from +z and 90 from +x, in degrees. */
  see(feet: number[], yaw: number, { pitch = 35, far = 24, seconds = FRAME } = {}): boolean {
    this.feet = feet;
    const a = (yaw * Math.PI) / 180, p = (pitch * Math.PI) / 180;
    const eye = [feet[0]! + Math.sin(a) * Math.cos(p) * far, feet[1]! + 1.8 + Math.sin(p) * far, feet[2]! + Math.cos(a) * Math.cos(p) * far];
    return this.indoors.update({ feet: this.metres(feet), eye: this.metres(eye), fixtures: this.fixtures }, seconds);
  }
  /** One layer from above, -z first: `#` stands, `o` is open and `.` is free. */
  plan(y: number, [x0, z0]: number[], [x1, z1]: number[]): string[] {
    const rows: string[] = [];
    for (let z = z0!; z <= z1!; z++) {
      let row = "";
      for (let x = x0!; x <= x1!; x++) row += !this.cells.solid(x, y, z) ? "." : this.indoors.open.has(this.cells.key(x, y, z)) ? "o" : "#";
      rows.push(row);
    }
    return rows;
  }
  opened(): number[][] {
    return [...this.indoors.open].map((key) => this.cells.cell(key)).map(({ x, y, z }) => [x, y, z]);
  }
}

describe("the cottage", () => {
  const f = cottageFixture(), { x: X, y: BASE, z: Z } = COTTAGE_AT, inside = [X + 4.5, BASE + 1, Z + 5.5];
  const watch = (): Watch => {
    const w = new Watch(f), doors = new Set<number>();
    for (const o of cottage().objects) {
      const high = { "furniture.door": 6, "furniture.window": 3 }[o.itemType] ?? 0, [wide, deep] = o.rotation % 2 ? [1, 2] : [2, 1];
      for (let y = 0; y < high; y++) for (let z = 0; z < deep!; z++) for (let x = 0; x < wide!; x++) doors.add(w.cells.key(X + o.x + x, BASE + o.y + y, Z + o.z + z));
    }
    w.doors = doors;
    return w;
  };
  const plan = (w: Watch, y: number) => w.plan(BASE + y, [X - 1, Z - 1], [X + 8, Z + 10]);

  it("opens its roof and the two walls before the eye, and keeps the far ones, the floor and the plinth", () => {
    const w = watch();
    expect(w.see(inside, 45)).toBe(true);
    expect(plan(w, 0)).toEqual(["..........", ".########.", ...Array(8).fill(".########."), ".########.", ".........."]);
    expect(plan(w, 1)).toEqual(["..........", ".###..###.", ...Array(8).fill(".#......o."), ".#ooooooo.", ".........."]);
    // The top plate stands on the far side, and nothing over it.
    expect(plan(w, 8)[1]).toBe(".########.");
    for (let y = 9; y < 15; y++) expect(plan(w, y).join("")).not.toContain("#");
    // The windows of the open walls go with them, and the door and the window behind the creature stay.
    const { indoors } = w;
    expect([[7, 3, 4], [3, 3, 9]].map(([x, y, z]) => indoors.covers(X + x!, BASE + y!, Z + z!))).toEqual([true, true]);
    expect([[3, 1, 0], [0, 3, 4], [5, 1, 6]].map(([x, y, z]) => indoors.covers(X + x!, BASE + y!, Z + z!))).toEqual([false, false, false]);
    expect(indoors.covers(X + 4, BASE + 12, Z + 5)).toBe(true);
  });

  it("finds the same room without its door and windows, whose holes are in the walls", () => {
    const { cells, doors } = watch();
    const at = [X + 4, BASE + 1, Z + 5] as const, whole = roomAt(cells, ...at, doors) as Room, bare = roomAt(cells, ...at) as Room;
    expect(whole.top).toBe(BASE + 9);
    expect(bare.top).toBe(whole.top);
    expect([...bare.free].sort()).toEqual([...whole.free].sort());
    expect([...bare.lid].sort()).toEqual([...whole.lid].sort());
    expect(roomAt(cells, X + 3, BASE + 1, Z)).toBe("doorway");
    expect(roomAt(cells, X + 3, BASE, Z - 1)).toBeUndefined();
  });

  it("opens and closes each wall once while the camera goes round, and nothing while it stands", () => {
    const w = watch();
    w.see(inside, 0);
    let changes = 0;
    for (let yaw = 0; yaw <= 360; yaw += 0.5) if (w.see(inside, yaw)) changes++;
    expect(changes).toBe(8);
    for (let i = 0; i < 50; i++) expect(w.see(inside, 360)).toBe(false);
    // At the angle where a wall opens, a camera that trembles does not make it flicker.
    let at = 0;
    while (!w.see(inside, at)) at += 0.5;
    for (let i = 0; i < 50; i++) expect(w.see(inside, at + (i % 2 ? 1 : -1))).toBe(false);
  });

  it("shows the room whole to an eye that is in it", () => {
    const w = watch();
    w.see([X + 2.5, BASE + 1, Z + 2.5], 45, { pitch: 15, far: 5 });
    expect(w.indoors.open.size).toBe(0);
  });

  it("changes nothing in the doorway, and closes a moment after the creature has left", () => {
    const w = watch(), step = (z: number, y = BASE + 1) => w.see([X + 4, y, Z + z], 45, { seconds: 0.02 });
    // From outside it stays closed up to the room.
    for (const z of [-4, -1.5, -0.5]) { step(z, BASE); expect(w.indoors.open.size).toBe(0); }
    for (let i = 0; i < 40; i++) step(0.5);
    expect(w.indoors.open.size).toBe(0);
    step(1.2);
    const open = w.indoors.open.size;
    expect(open).toBeGreaterThan(300);
    // To and fro on either side of the sill.
    for (let i = 0; i < 200; i++) step(i % 2 ? 0.9 : 1.1);
    expect(w.indoors.open.size).toBe(open);
    for (let i = 0; i < 40; i++) step(0.5);
    expect(w.indoors.open.size).toBe(open);
    step(-0.5, BASE);
    expect(w.indoors.open.size).toBe(open);
    for (let i = 0; i < 20; i++) step(-0.5, BASE);
    expect(w.indoors.open.size).toBe(0);
  });

  it("asks for no doors and no blocks of a creature outdoors, or with nothing to look at", () => {
    const w = watch();
    for (let i = 0; i < 20; i++) w.see([X - 8, BASE, Z + i / 10], 45);
    expect(w.fixtures).not.toHaveBeenCalled();
    const kind = vi.spyOn(w.cells, "kind"), top = vi.spyOn(w.cells, "top");
    for (let i = 0; i < 20; i++) w.indoors.update(undefined, FRAME);
    expect(kind).not.toHaveBeenCalled();
    expect(top).not.toHaveBeenCalled();
    w.see(inside, 45);
    kind.mockClear();
    for (let i = 0; i < 20; i++) w.see(inside, 45);
    // While nothing moves only the block of its feet is looked at.
    expect(kind.mock.calls.length).toBeLessThanOrEqual(20);
    expect(w.fixtures).toHaveBeenCalledTimes(1);
  });

  it("follows a block that is taken out of the wall", () => {
    const w = watch();
    w.see(inside, 45);
    const gone = { x: X + 7, y: BASE + 2, z: Z + 2 }, { ground } = editFixture(f, [{ pos: gone, to: "air" }]);
    const cells = new Cells(ground, f.rules.materials), key = cells.key(gone.x, gone.y, gone.z);
    expect(w.indoors.open.has(key)).toBe(true);
    w.indoors.ground(cells);
    w.see(inside, 45);
    // The hole is an opening of the open wall now.
    expect(w.indoors.open.has(key)).toBe(true);
    expect(cells.solid(gone.x, gone.y, gone.z)).toBe(false);
  });
});

describe("houses of any shape", () => {
  it("opens a hut without a door, and leaves what is built in it", () => {
    const w = new Watch(world((set) => {
      hut(set, "plank", [10, 10], [17, 17]);
      box(set, "air", [13, Y, 10], [14, Y + 3, 10]);
      box(set, "air", [17, Y + 2, 13], [17, Y + 2, 14]);
      // A table of blocks and a step.
      set(12, Y, 12, "log");
      set(15, Y, 15, "log");
    }));
    w.see([13.5, Y, 14.5], 45);
    expect(w.plan(Y, [9, 9], [18, 18])).toEqual(["..........", ".###..###.", ".#......o.", ".#.#....o.", ".#......o.", ".#......o.", ".#....#.o.", ".#......o.", ".#ooooooo.", ".........."]);
    expect(w.plan(Y + 4, [9, 9], [18, 18])[1]).toBe(".########.");
    expect(w.plan(Y + 5, [9, 9], [18, 18])).toEqual(Array(10).fill("oooooooooo"));
  });

  it("leaves the house next door whole though their eaves touch, and opens it when it stands in the way", () => {
    const w = new Watch(world((set) => {
      hut(set, "plank", [6, 16], [12, 23]);
      hut(set, "brick", [15, 16], [22, 24]);
    }));
    w.see([9.5, Y, 19.5], 0);
    expect(w.opened().every(([x]) => x! <= 13)).toBe(true);
    // From the other side one looks through it.
    w.see([9.5, Y, 19.5], 90, { pitch: 10, seconds: LONG });
    expect(w.indoors.rooms).toHaveLength(2);
    expect(w.plan(Y, [14, 19], [23, 19])).toEqual([".o......o."]);
    expect(w.plan(Y + 5, [14, 19], [23, 19])).toEqual(["oooooooooo"]);
    expect(w.plan(Y, [15, 16], [22, 16])).toEqual(["########"]);
  });

  it("opens the room in front of the creature's own", () => {
    const w = new Watch(world((set) => {
      hut(set, "cobble", [10, 10], [17, 21]);
      box(set, "cobble", [10, Y, 15], [17, Y + 4, 15]);
      box(set, "air", [12, Y, 15], [13, Y + 3, 15]);
    }));
    w.see([13.5, Y, 12.5], 0, { pitch: 15 });
    expect(w.indoors.rooms).toHaveLength(2);
    expect(w.plan(Y, [10, 10], [17, 21])).toEqual(["########", ...Array(4).fill("#......#"), "#o..ooo#", ...Array(5).fill("#......#"), "#oooooo#"]);
    // The creature's own room is the one in front now, and the one behind it stays closed.
    w.see([13.5, Y, 18.5], 0, { pitch: 15, seconds: LONG });
    expect(w.indoors.rooms).toHaveLength(1);
    expect(w.plan(Y, [10, 10], [17, 21])[5]).toBe("##..####");
    expect(w.plan(Y + 5, [10, 10], [17, 21])[2]).toBe("########");
  });

  it("opens one storey, and never the one below", () => {
    const w = new Watch(world((set) => {
      hut(set, "stone_wall", [10, 10], [17, 17], 11, 0);
      box(set, "plank", [11, Y + 5, 11], [16, Y + 5, 16]);
      // A hatch for the ladder, on the side of the eye.
      set(16, Y + 5, 16, "air");
    }));
    w.see([14.5, Y, 14.5], 45);
    expect(w.opened().every(([, y]) => y! >= Y)).toBe(true);
    expect(w.plan(Y + 5, [10, 10], [17, 17]).join("")).not.toContain("#");
    expect(w.plan(Y + 7, [10, 10], [17, 17]).join("")).not.toContain("#");
    w.see([14.5, Y + 6, 14.5], 45, { seconds: LONG });
    expect(w.opened().every(([, y]) => y! >= Y + 6)).toBe(true);
    expect(w.plan(Y + 6, [10, 10], [17, 17])).toEqual(["########", ...Array(6).fill("#......o"), "#ooooooo"]);
  });

  it("counts a lower part of the floor as part of the room", () => {
    const w = new Watch(world((set) => {
      box(set, "stone", [4, Y, 4], [24, Y + 1, 24]);
      hut(set, "plank", [10, 10], [17, 17], 7);
      box(set, "stone", [11, Y, 11], [16, Y, 16]);
      box(set, "stone", [11, Y + 1, 11], [13, Y + 1, 16]);
    }));
    w.see([12.5, Y + 2, 14.5], 45);
    expect(w.plan(Y + 2, [10, 10], [17, 17])[1]).toBe("#......o");
    expect(w.plan(Y + 1, [10, 10], [17, 17])[1]).toBe("####...o");
  });

  it("opens a hut of earth like any other", () => {
    const w = new Watch(world((set) => {
      box(set, "dirt", [10, Y, 10], [13, Y + 4, 13]);
      box(set, "air", [11, Y, 11], [12, Y + 3, 12]);
      box(set, "air", [11, Y, 13], [11, Y + 3, 13]);
    }));
    w.see([12, Y, 12], 45);
    expect(w.plan(Y, [10, 10], [13, 13])).toEqual(["####", "#..o", "#..o", "#.oo"]);
    expect(w.plan(Y + 4, [10, 10], [13, 13]).join("")).not.toContain("#");
  });

  it("opens nothing for a creature under the eaves", () => {
    const w = new Watch(world((set) => hut(set, "plank", [10, 10], [17, 17])));
    for (let i = 0; i < 20; i++) w.see([13.5, Y, 9.5], 0);
    expect(w.indoors.open.size).toBe(0);
  });
});

describe("under rock, or a roof without walls", () => {
  const hill = (set: Setter) => {
    box(set, "stone", [4, Y, 4], [40, Y + 20, 34]);
    box(set, "air", [18, Y, 20], [25, Y + 4, 27]);
    box(set, "air", [20, Y, 28], [22, Y + 3, 34]);
  };

  it("opens only what stands between the eye and the creature", () => {
    const w = new Watch(world(hill)), feet = [22, Y, 24];
    // It first waits, as it may only pass by.
    w.see(feet, 30, { pitch: 50, far: 50 });
    expect(w.indoors.open.size).toBe(0);
    for (let i = 0; i < 5; i++) w.see(feet, 30, { pitch: 50, far: 50 });
    const opened = w.opened();
    expect(opened.length).toBeGreaterThan(50);
    // The hole is a cone to the eye: as wide as the creature needs, and no floor is taken.
    for (const [x, y, z] of opened) {
      expect(y).toBeGreaterThanOrEqual(Y);
      const p = [x! + 0.5 - feet[0]!, y! + 0.5 - feet[1]! - 1.8, z! + 0.5 - feet[2]!];
      const way = [Math.sin(Math.PI / 6) * Math.cos(0.8727), Math.sin(0.8727), Math.cos(Math.PI / 6) * Math.cos(0.8727)];
      const along = p.reduce((sum, v, i) => sum + v * way[i]!, 0);
      expect(Math.hypot(...p.map((v, i) => v - way[i]! * along))).toBeLessThan(4.2);
    }
    // Once there is a clear view, through the mouth of the cave, it closes.
    for (let i = 0; i < 8; i++) w.see([21.5, Y, 30], 0, { pitch: 8, far: 30 });
    expect(w.indoors.open.size).toBe(0);
  });

  it("opens nothing for an eye in the rock, which looks out of it, and nothing under water", () => {
    const w = new Watch(world(hill));
    for (let i = 0; i < 5; i++) w.see([22, Y, 24], 30, { pitch: 30, far: 9 });
    expect(w.indoors.open.size).toBe(0);
    const pool = new Watch(world((set) => {
      hill(set);
      box(set, "water", [6, Y + 20, 6], [38, Y + 20, 32]);
    }, [body("wb_pool", { x: 6, y: Y + 20, z: 6 }, (Y + 21) * 500)]));
    for (let i = 0; i < 5; i++) pool.see([22, Y, 24], 30, { pitch: 75, far: 60 });
    expect(pool.indoors.open.size).toBe(0);
  });

  it("makes a hole in the roof of a pavilion only when that hides the creature", () => {
    const w = new Watch(world((set) => {
      box(set, "thatch", [10, Y + 5, 10], [22, Y + 5, 22]);
      for (const x of [10, 22]) for (const z of [10, 22]) box(set, "log", [x, Y, z], [x, Y + 4, z]);
    }));
    for (let i = 0; i < 5; i++) w.see([16.5, Y, 16.5], 0, { pitch: 5 });
    expect(w.indoors.open.size).toBe(0);
    for (let i = 0; i < 5; i++) w.see([16.5, Y, 16.5], 45, { pitch: 60 });
    expect(w.opened().every(([, y]) => y === Y + 5)).toBe(true);
    expect(w.indoors.open.size).toBeGreaterThan(8);
    expect(w.indoors.open.size).toBeLessThan(60);
  });
});

describe("which creature is watched, and from how far", () => {
  it("opens for a close view, and holds on a little longer than it takes to begin", () => {
    const at = (height: number, followed: boolean, open: boolean) => closeEnough({ height }, followed, open);
    expect([4, 12.5].map((h) => at(h, false, false))).toEqual([true, true]);
    // The home, the island and the map show houses.
    for (const followed of [true, false]) expect([46, 235].map((h) => at(h, followed, true))).toEqual([false, false]);
    expect([at(16, false, false), at(16, false, true), at(26, true, false), at(26, true, true)]).toEqual([false, true, false, true]);
  });

  it("looks at a creature near the middle of the view", () => {
    const view = { target: [10, 5, 10] as [number, number, number], height: 10 };
    const at = (far: number, open: boolean) => looksAt(view, { x: 10 + far, y: 5, z: 10 }, open);
    expect([at(4, false), at(5.5, false), at(5.5, true), at(7, true)]).toEqual([true, false, true, false]);
  });
});
