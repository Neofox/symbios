import { describe, expect, it } from "vitest";
import { Door, DOOR_AHEAD, type Doorway, type Leaf, leafAt, roomFor, type Solid, WIDE, type Walker } from "./door.ts";

const V = 1 / 16;
/** furniture.door's leaf: 12 × 40 × 6 voxels about its hinge at the left jamb. */
const leaf: Leaf = { hinge: { x: -6 * V, z: 0 }, min: { x: 0, y: 0, z: -3 * V }, max: { x: 12 * V, y: 40 * V, z: 3 * V } };
const turned = (rotation: number): Doorway => ({ x: 20, y: 7, z: -30, yaw: (rotation * Math.PI) / 2, halfWidth: 0.5, halfDepth: 0.25, leaf });
const TURNS = [0, 1, 2, 3];
const SIDES = [1, -1] as const;
/** The two columns of blocks that lead through the doorway. */
const LANES = [-0.25, 0.25];
/** Half the width of the creature's trunk. */
const SHOULDERS = 0.35;
const DT = 1 / 60;
const free: Solid = () => false;

/** A point of the door's own frame in the world. */
function world(d: Doorway, x: number, z: number) {
  return { x: d.x + x * Math.cos(d.yaw) + z * Math.sin(d.yaw), z: d.z - x * Math.sin(d.yaw) + z * Math.cos(d.yaw) };
}
/** Whether a world point lies in a box given in the door's frame. */
const boxed = (d: Doorway, x0: number, x1: number, z0: number, z1: number, y1 = 3): Solid => (wx, wy, wz) => {
  const dx = wx - d.x, dz = wz - d.z;
  const x = dx * Math.cos(d.yaw) - dz * Math.sin(d.yaw), z = dx * Math.sin(d.yaw) + dz * Math.cos(d.yaw);
  return x > x0 && x < x1 && z > z0 && z < z1 && wy > d.y && wy < d.y + y1;
};
const wall = (d: Doorway): Solid => {
  const left = boxed(d, -9, -0.5, -0.25, 0.25), right = boxed(d, 0.5, 9, -0.25, 0.25);
  return (x, y, z) => left(x, y, z) || right(x, y, z);
};

/** A creature at a point of the door's frame that walks (`dx`, `dz`) from there, or stands. */
function walker(d: Doorway, x: number, z: number, [dx, dz]: readonly [number, number] = [0, 0], speed = 1.2, y = d.y): Walker {
  const moves = dx !== 0 || dz !== 0;
  return { ...world(d, x, z), y, yaw: d.yaw + Math.atan2(dx, dz), speed: moves ? speed : 0, way: moves ? [world(d, x + dx * DOOR_AHEAD, z + dz * DOOR_AHEAD)] : [world(d, x, z)] };
}

/** The distance on the ground from a point of the door's frame to the leaf turned by `turn`. */
function toLeaf(turn: number, x: number, z: number): number {
  const at = leafAt(leaf, 0.25, turn);
  const dx = x - at.x, dz = z - at.z, s = Math.sin(at.yaw), c = Math.cos(at.yaw);
  const lx = dx * c - dz * s, lz = dx * s + dz * c;
  return Math.hypot(Math.max(0, leaf.min.x - lx, lx - leaf.max.x), Math.max(0, leaf.min.z - lz, lz - leaf.max.z));
}

/** Runs a creature along corners of the door's frame, one frame at a time, and gives the leaf's turn at each. */
function pass(d: Doorway, path: [number, number][], { speed = 1.2, solid = wall(d), door = new Door(), dt = DT } = {}) {
  const frames: { x: number; z: number; turn: number }[] = [];
  let [x, z] = path[0]!;
  for (const [tx, tz] of path.slice(1)) {
    const length = Math.hypot(tx - x, tz - z), dir = [(tx - x) / length, (tz - z) / length] as const;
    for (let left = length; left > 1e-9; ) {
      frames.push({ x, z, turn: door.update(d, [walker(d, x, z, dir, speed)], solid, dt) });
      const step = Math.min(left, speed * dt);
      x += dir[0] * step;
      z += dir[1] * step;
      left -= step;
    }
  }
  const stand = (seconds: number) => {
    let turn = 0;
    for (let t = 0; t < seconds; t += dt) turn = door.update(d, [walker(d, x, z)], solid, dt);
    return turn;
  };
  return { frames, door, stand, at: (f: (p: { x: number; z: number }) => boolean) => frames.find(f)!.turn };
}

describe("leafAt", () => {
  it("is the authored leaf when shut, and folds back against the wall without entering it", () => {
    const shut = leafAt(leaf, 0.25, 0);
    expect([shut.x, shut.z]).toEqual([leaf.hinge.x, leaf.hinge.z]);
    expect(Math.abs(shut.yaw)).toBe(0);
    for (const side of SIDES) {
      expect(leafAt(leaf, 0.25, side * 1e-9).x).toBeCloseTo(leaf.hinge.x, 6);
      expect(leafAt(leaf, 0.25, side * 1e-9).z).toBeCloseTo(0, 6);
      for (let i = 0; i <= 60; i++) {
        const turn = (side * WIDE * i) / 60;
        // The wall beside the doorway, from the jamb on, over its whole depth.
        for (let x = -0.4; x > -1.5; x -= 0.05) for (const z of [-0.25, -0.1, 0, 0.1, 0.25]) if (i > 0) expect(toLeaf(turn, x, z), `${turn} at ${x}, ${z}`).toBeGreaterThan(0);
      }
      // Open, both ways through are clear of it.
      for (const x of LANES) for (let z = -2; z <= 2; z += 0.1) expect(toLeaf(side * WIDE, x, z)).toBeGreaterThan(SHOULDERS);
    }
  });
});

describe("a creature that comes through", () => {
  for (const rotation of TURNS) {
    for (const from of SIDES) {
      it.each([1.2, 2.4])(`finds it open, turned ${rotation}, from ${from > 0 ? "+Z" : "-Z"}, at %f m/s, and shut behind it`, (speed) => {
        for (const x of LANES) {
          const { frames, stand, at } = pass(turned(rotation), [[x, from * 4], [x, -from * 8]], { speed });
          expect(at((p) => p.z * from < 2.2)).toBe(0);
          // Away from the creature, all the way before its middle is at the wall.
          expect(at((p) => p.z * from < 0.2)).toBeCloseTo(-from * WIDE, 6);
          for (const p of frames) {
            // Its body reaches half a metre ahead.
            if (p.turn === 0) expect(Math.abs(p.z)).toBeGreaterThan(0.69);
            expect(toLeaf(p.turn, p.x, p.z), `${p.x}, ${p.z}: ${p.turn}`).toBeGreaterThan(SHOULDERS);
          }
          // It waits until the body is out of its way.
          expect(at((p) => p.z * from < -1.2)).toBeCloseTo(-from * WIDE, 6);
          expect(frames.at(-1)!.turn).toBe(0);
          expect(stand(3)).toBe(0);
        }
      });
    }
  }

  it("follows the recorded ways: sideways in the doorway, and in from the front of the wall", () => {
    // The home trip, ticks 36,190 to 36,218 and 40,502 to 40,536, in the cottage door's own frame.
    const out = pass(turned(2), [[-0.25, -3.5], [-0.25, 0], [0.25, 0], [0.25, 3]]);
    for (const p of out.frames) if (Math.abs(p.z) > 0.25) expect(toLeaf(p.turn, p.x, p.z)).toBeGreaterThan(SHOULDERS);
    expect(out.at((p) => p.z > 0.3)).toBeCloseTo(WIDE, 6);
    expect(out.stand(2)).toBe(0);
    const into = pass(turned(2), [[-1.25, 1], [-1.25, 0.5], [-0.25, 0.5], [-0.25, -2]]);
    // Along the wall nothing yet tells that it will turn in.
    expect(into.at((p) => p.x > -0.3)).toBe(0);
    expect(into.at((p) => p.z < -0.2)).toBeCloseTo(-WIDE, 6);
    expect(into.stand(2)).toBe(0);
  });
});

describe("a creature that does not go through", () => {
  it.each(TURNS)("stays shut for one that passes by, works, sleeps or stands near it, turned %i quarters", (rotation) => {
    const d = turned(rotation);
    for (const side of SIDES) {
      for (const z of [0.5, 1, 1.75]) for (const to of [4, -4]) for (const p of pass(d, [[-to, side * z], [to, side * z]]).frames) expect(p.turn).toBe(0);
      const door = new Door();
      // Digging and building in the wall beside it, placing ladders, and working inside in line with it (home trip).
      for (const [x, z] of [[-1.25, 1], [1.25, 1], [1.25, 0.5], [-0.25, 2], [0.25, 0.75], [0, 0.6]] as const)
        for (let i = 0; i < 90; i++) expect(door.update(d, [walker(d, x, side * z)], wall(d), DT)).toBe(0);
      // Out and away from it, and to a place short of it.
      expect(door.update(d, [walker(d, 0.25, side * 2, [0, side])], wall(d), DT)).toBe(0);
      expect(door.update(d, [{ ...walker(d, 0.25, side * 0.9, [0, -side]), way: [world(d, 0.25, side * 0.5)] }], wall(d), DT)).toBe(0);
      // Toward the wall beside it, and on the roof or under the floor.
      expect(door.update(d, [walker(d, 0.75, side * 0.9, [0, -side])], wall(d), DT)).toBe(0);
      for (const y of [d.y + 3, d.y - 2]) expect(door.update(d, [walker(d, 0.25, side * 0.8, [0, -side], 1.2, y)], wall(d), DT)).toBe(0);
    }
  });

  it("opens from the ground half a metre under its floor", () => {
    const d = turned(2);
    expect(new Door().update(d, [walker(d, 0.25, 1, [0, -1], 1.2, d.y - 0.5)], wall(d), DT)).not.toBe(0);
  });
});

describe("a creature that stops", () => {
  it("stays open while it stands in the doorway, and shuts when it has gone back", () => {
    for (const from of SIDES) {
      const first = pass(turned(0), [[0.25, from * 3], [0.25, 0]]);
      expect(first.stand(20)).toBeCloseTo(-from * WIDE, 6);
      const back = pass(turned(0), [[0.25, 0], [0.25, from * 3]], { door: first.door });
      for (const p of back.frames) expect(toLeaf(p.turn, p.x, p.z)).toBeGreaterThan(SHOULDERS);
      expect(back.stand(1)).toBe(0);
    }
  });

  it("does not shut on one that stops before it or just behind it", () => {
    const before = pass(turned(1), [[-0.25, 3], [-0.25, 0.55]]);
    expect(before.stand(20)).toBeCloseTo(-WIDE, 6);
    const behind = pass(turned(1), [[-0.25, 3], [-0.25, -0.9]]);
    expect(behind.stand(20)).toBeCloseTo(-WIDE, 6);
  });

  it("swings once for one that goes out, veers off and crosses back before it", () => {
    for (const rotation of TURNS) for (const [x, z] of [[-0.5, -1.75], [0.5, -1.75], [-0.75, -1.6], [0.75, -1.6]] as const) {
      const { frames, stand } = pass(turned(rotation), [[0.25, 3], [0.25, -0.9], [x, z], [-Math.sign(x) * 3, z]], { speed: 1.4 });
      const swings = frames.map((f) => Math.abs(f.turn)).filter((t, i, all) => i > 0 && t !== all[i - 1])
        .map((t, i, all) => Math.sign(t - (all[i - 1] ?? 0))).filter((s, i, all) => s !== all[i - 1]);
      expect(swings.length, `${rotation} ${x} ${z}: ${swings}`).toBeLessThanOrEqual(2);
      expect(stand(3)).toBe(0);
    }
  });

  it("opens again from where it is for one that comes while it closes", () => {
    const d = turned(0);
    const { door } = pass(d, [[0.25, 3], [0.25, -1.6]]);
    let turn = 0, last = -WIDE;
    for (let i = 0; i < 85; i++) turn = door.update(d, [walker(d, 0.25, -3)], wall(d), DT);
    expect(Math.abs(turn)).toBeLessThan(WIDE);
    expect(turn).toBeLessThan(0);
    last = turn;
    // From the side it stands open to: it goes back the same way, never across the doorway.
    for (let i = 0; i < 60; i++) {
      turn = door.update(d, [walker(d, 0.25, -1, [0, 1])], wall(d), DT);
      expect(turn).toBeLessThanOrEqual(last);
      last = turn;
    }
    expect(turn).toBeCloseTo(-WIDE, 6);
  });
});

describe("two creatures", () => {
  it("opens for either and waits for the last", () => {
    const d = turned(3);
    const door = new Door();
    const asleep = walker(d, 1, 3);
    let turn = 0;
    const at = (z1: number, z2: number) => (turn = door.update(d, [asleep, walker(d, -0.25, z1, [0, -1]), walker(d, 0.25, z2, [0, 1])], wall(d), DT));
    for (let i = 0; i < 400; i++) {
      const z1 = 3 - i * 0.02, z2 = -5 + i * 0.02;
      at(z1, z2);
      if (Math.abs(z1) < 0.2 || Math.abs(z2) < 0.2) expect(turn).toBeCloseTo(-WIDE, 6);
    }
    for (let i = 0; i < 120; i++) at(-5, 3);
    expect(turn).toBe(0);
  });
});

describe("room for the leaf", () => {
  it.each(TURNS)("swings to the other side where a wall or furniture is in the way, turned %i quarters", (rotation) => {
    const d = turned(rotation);
    for (const from of SIDES) {
      // A chest beside the door on the far side, then a wall across it.
      for (const [x0, x1, z0, z1, top] of [[-1.5, -0.7, 0.3, 0.9, 0.6], [-2, 2, 0.75, 1, 3]] as const) {
        const [a, b] = from > 0 ? [-z1, -z0] : [z0, z1];
        const thing = boxed(d, x0, x1, a, b, top), walls = wall(d);
        const solid: Solid = (x, y, z) => thing(x, y, z) || walls(x, y, z);
        expect(roomFor(d, -from as 1 | -1, solid)).toBeLessThan(WIDE);
        expect(roomFor(d, from, solid)).toBe(WIDE);
        for (const x of LANES) {
          // It comes to a stop in the doorway: the wall is in its way too.
          const { frames } = pass(d, [[x, from * 4], [x, 0]], { solid });
          expect(frames.at(-1)!.turn).toBeCloseTo(from * WIDE, 6);
          for (const p of frames) expect(toLeaf(p.turn, p.x, p.z), `${p.x}, ${p.z}: ${p.turn}`).toBeGreaterThan(SHOULDERS);
        }
      }
    }
  });

  it.each(TURNS)("never swings toward one that is already at it, turned %i quarters", (rotation) => {
    const d = turned(rotation);
    for (const from of SIDES) {
      // Something against the wall beside the far side of the door: there is room to open, but not all the way.
      const [a, b] = from > 0 ? [-0.7, -0.3] : [0.3, 0.7];
      const thing = boxed(d, -1.5, -1.05, a, b), walls = wall(d);
      const solid: Solid = (x, y, z) => thing(x, y, z) || walls(x, y, z);
      const far = roomFor(d, -from as 1 | -1, solid);
      expect(far).toBeGreaterThan(1.4);
      expect(far).toBeLessThan(WIDE);
      for (const along of SIDES) for (const x of LANES) {
        // In from along the wall, or from a stand right before the door.
        for (const path of [[[along * 3, from * 0.5], [x, from * 0.5], [x, -from * 3]], [[x, from * 0.8], [x, -from * 3]]] as [number, number][][]) {
          const { frames } = pass(d, path, { solid });
          for (const p of frames) expect(p.turn * from, `${p.x}, ${p.z}`).toBeLessThanOrEqual(0);
          expect(Math.max(...frames.map((p) => Math.abs(p.turn)))).toBeCloseTo(far, 6);
        }
        // One that comes straight on from afar still has the leaf out of its way in time, on its own side.
        const { frames } = pass(d, [[x, from * 4], [x, 0]], { solid });
        expect(frames.at(-1)!.turn).toBeCloseTo(from * WIDE, 6);
        for (const p of frames) expect(toLeaf(p.turn, p.x, p.z)).toBeGreaterThan(SHOULDERS);
      }
    }
  });

  it("opens as far as there is room, and stays shut with none", () => {
    const d = turned(0);
    const walls = wall(d);
    // A corridor as wide as the doorway: a wall beside the hinge, on both sides of the door.
    const corridor = boxed(d, -2, -0.5, -3, 3), tight = boxed(d, -2, 2, 0.3, 3), other = boxed(d, -2, 2, -3, -0.3);
    const { frames } = pass(d, [[0.25, 3], [0.25, 0]], { solid: (x, y, z) => walls(x, y, z) || corridor(x, y, z) });
    expect(frames.at(-1)!.turn).toBeLessThan(-1.3);
    expect(frames.at(-1)!.turn).toBeGreaterThan(-WIDE);
    for (const p of pass(d, [[0.25, 3], [0.25, 0]], { solid: (x, y, z) => tight(x, y, z) || other(x, y, z) }).frames) expect(p.turn).toBe(0);
  });

  it("opens with no wall round it", () => {
    expect(pass(turned(1), [[0.25, 3], [0.25, 0]], { solid: free }).frames.at(-1)!.turn).toBeCloseTo(-WIDE, 6);
  });
});

describe("no swing", () => {
  const d = turned(2);
  const once = (w: Walker[], door = new Door()) => door.update(d, w, wall(d), DT, true);

  it("is at once as the creature has it after a seek", () => {
    expect(once([])).toBe(0);
    expect(once([walker(d, 0.25, 0)])).not.toBe(0);
    expect(once([walker(d, 0.25, 0.8, [0, -1])])).toBeCloseTo(-WIDE, 9);
    // Just past it, still in the leaf's way.
    expect(once([walker(d, 0.25, -1, [0, -1])])).toBeCloseTo(-WIDE, 9);
    expect(once([walker(d, 0.25, -2.5, [0, -1])])).toBe(0);
    expect(once([walker(d, 1.25, 1)])).toBe(0);
    expect(once([walker(d, -0.25, 2)])).toBe(0);
    // And shut at once, from open.
    const { door } = pass(d, [[0.25, 3], [0.25, 0]]);
    expect(door.update(d, [walker(d, 0.25, 40)], wall(d), DT, true)).toBe(0);
  });

  it("stays where it is while no time is played", () => {
    const { door, frames } = pass(d, [[0.25, 3], [0.25, 0.8]]);
    const half = door.update(d, [walker(d, 0.25, 0.8, [0, -1])], wall(d), 0);
    expect(Math.abs(half)).toBeLessThan(WIDE);
    expect(half).toBeCloseTo(frames.at(-1)!.turn, 1);
    for (let i = 0; i < 30; i++) expect(door.update(d, [walker(d, 0.25, 0.8, [0, -1])], wall(d), 0)).toBe(half);
    for (let i = 0; i < 30; i++) expect(door.update(d, [walker(d, 5, 5)], wall(d), 0)).toBe(half);
  });

  it("does not flap when a fast replay shows a creature here and there", () => {
    const door = new Door();
    let turns = 0, last = 0, dir = 0;
    for (let i = 0; i < 600; i++) {
      // Another place every three frames, in the doorway now and then.
      const n = Math.floor(i / 3) % 7;
      const w = n === 0 ? walker(d, 0.25, 0) : walker(d, 3 + n, n % 2 ? 6 : -6, [0, 1]);
      const turn = door.update(d, [w], wall(d), DT);
      const now = Math.sign(turn - last);
      if (now !== 0 && now !== dir) {
        dir = now;
        turns++;
      }
      last = turn;
    }
    expect(turns).toBeLessThanOrEqual(1);
  });
});
