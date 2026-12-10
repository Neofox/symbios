import type { BufferAttribute } from "three";
import { describe, expect, it } from "vitest";
import { body, editBetween, editFixture, fixture, floor } from "../blocks/test-fixture.ts";
import { createFireflies } from "./fireflies.ts";

// Default fixture (origin (-4, -2, -4) m, 0.5 m blocks): a meadow tops out at 0.5 m on x < 4 m,
// stone elsewhere; a pool (pond bed at layer 4, water at layers 5..6, level 1.5 m) at x, z 8..12 m.
const meadow = fixture((set) => {
  floor(set);
  for (let x = 0; x < 32; x++)
    for (let z = 0; z < 32; z++) {
      const pond = x >= 24 && z >= 24;
      set(x, 4, z, pond ? "pond_bed" : x < 16 ? "meadow_grass" : "stone");
      if (pond) for (const y of [5, 6]) set(x, y, z, "water");
    }
}, [body("wat_pool", { x: 24, y: 5, z: 24 }, 1500)]);
const { ground } = meadow;

describe("fireflies on the verified block world", () => {
  it("hover over the meadow and above the pond's surface, never over bare stone", () => {
    const f = createFireflies(ground, 40);
    const a = f.points.geometry.getAttribute("position");
    expect(a.count).toBe(40);
    let overPond = 0;
    for (let i = 0; i < a.count; i++) {
      const [x, y, z] = [a.getX(i), a.getY(i), a.getZ(i)];
      const pond = x >= 8 && z >= 8;
      expect(pond || x < 4, `over stone at ${x},${z}`).toBe(true);
      expect(y).toBeGreaterThanOrEqual((pond ? 1.5 : 0.5) + 0.35);
      expect(y).toBeLessThanOrEqual((pond ? 1.5 : 0.5) + 1.25);
      if (pond) overPond++;
    }
    expect(overPond).toBeGreaterThan(0);
    f.dispose();
  });

  it("reground moves only fireflies over changed chunks", () => {
    const f = createFireflies(ground, 40);
    const a = f.points.geometry.getAttribute("position") as BufferAttribute;
    const before = Array.from({ length: a.count }, (_, i) => [a.getX(i), a.getY(i), a.getZ(i)] as const);
    // A plank layer over the whole meadow of chunk column (0, 0): its tops rise one block.
    const writes: { pos: { x: number; y: number; z: number }; to: string }[] = [];
    for (let x = 0; x < 16; x++) for (let z = 0; z < 16; z++) writes.push({ pos: { x, y: 5, z }, to: "plank" });
    const edit = editFixture(meadow, writes);
    expect(edit.pub.changedChunks).toEqual([0]);
    const version = a.version;
    f.reground(edit.ground, edit.pub.changedChunks, edit.pub.changedBodies);
    expect(a.version).toBeGreaterThan(version);
    let moved = 0;
    let kept = 0;
    const v = ground.store.volume;
    for (let i = 0; i < a.count; i++) {
      const [x, y, z] = before[i]!;
      const column = Math.floor((x - v.origin.x) / v.blockMeters) < 16 && Math.floor((z - v.origin.z) / v.blockMeters) < 16;
      // Same firefly, same place: only the height follows the new ground, a block higher.
      expect([a.getX(i), a.getZ(i)]).toEqual([x, z]);
      if (column) {
        expect(a.getY(i)).toBeCloseTo(y + 0.5, 5);
        moved++;
      } else {
        expect(a.getY(i)).toBe(y);
        kept++;
      }
    }
    expect(moved).toBeGreaterThan(0);
    expect(kept).toBeGreaterThan(0);
    f.dispose();
  });

  it("fireflies over a body follow its level", () => {
    // Plan 5, V2: the pool drops from 1.5 m to 1.3 m with no cell or chunk change; only its body changes.
    const f = createFireflies(ground, 40);
    const a = f.points.geometry.getAttribute("position") as BufferAttribute;
    const before = Array.from({ length: a.count }, (_, i) => [a.getX(i), a.getY(i), a.getZ(i)] as const);
    const lower = fixture((set) => {
      floor(set);
      for (let x = 0; x < 32; x++)
        for (let z = 0; z < 32; z++) {
          const pond = x >= 24 && z >= 24;
          set(x, 4, z, pond ? "pond_bed" : x < 16 ? "meadow_grass" : "stone");
          if (pond) for (const y of [5, 6]) set(x, y, z, "water");
        }
    }, [body("wat_pool", { x: 24, y: 5, z: 24 }, 1300)]);
    const edit = editBetween(meadow, lower);
    expect(edit.pub.changedChunks).toEqual([]);
    expect(edit.pub.changedBodies).toEqual(["wat_pool"]);
    f.reground(edit.ground, edit.pub.changedChunks, edit.pub.changedBodies);
    let overPond = 0;
    for (let i = 0; i < a.count; i++) {
      const [x, y, z] = before[i]!;
      if (x >= 8 && z >= 8) {
        expect(a.getY(i)).toBeCloseTo(y - 0.2, 5);
        overPond++;
      } else expect(a.getY(i)).toBe(y);
    }
    expect(overPond).toBeGreaterThan(0);
    f.dispose();
  });

  it("fireflies follow a merge into a survivor that did not change", () => {
    // The pool wb_p (x 24..31, z 16..31, level 1.5 m) meets the sea (z 0..14, level 1.25 m) through
    // one cell at (24,5,15), in chunk 1. The sea keeps every field, so only the removed wb_p is a
    // changed body, and no chunk of the pool's columns changed: only the previous Ground knows them.
    const world = (merged: boolean) => fixture((set) => {
      floor(set);
      for (let x = 0; x < 32; x++)
        for (let z = 0; z < 32; z++) {
          const pool = x >= 24 && z >= 16;
          set(x, 4, z, z <= 15 ? "stone" : pool ? "pond_bed" : "meadow_grass");
          for (const y of [5, 6]) {
            if (z <= 14 || pool) set(x, y, z, "water");
            else if (z === 15) set(x, y, z, x === 24 && y === 5 ? (merged ? "water" : "air") : "stone");
          }
        }
    }, merged ? [body("wb_sea", { x: 0, y: 5, z: 0 }, 1250, "sea")] : [body("wb_p", { x: 24, y: 5, z: 16 }, 1500), body("wb_sea", { x: 0, y: 5, z: 0 }, 1250, "sea")]);
    const before = world(false);
    const f = createFireflies(before.ground, 40);
    const a = f.points.geometry.getAttribute("position") as BufferAttribute;
    const was = Array.from({ length: a.count }, (_, i) => [a.getX(i), a.getY(i), a.getZ(i)] as const);
    const edit = editBetween(before, world(true));
    expect(edit.pub.changedChunks).toEqual([1]); // chunk column (1, 0): x 4..12 m, z -4..4 m
    expect(edit.pub.changedBodies).toEqual(["wb_p"]);
    expect(edit.ground.bodyChunks("wb_p")).toEqual([]);
    f.reground(edit.ground, edit.pub.changedChunks, edit.pub.changedBodies);
    let overPool = 0;
    for (let i = 0; i < a.count; i++) {
      const [x, y, z] = was[i]!;
      if (x >= 8 && z >= 4) {
        expect(a.getY(i), `${x},${z}`).toBeCloseTo(y - 0.25, 5);
        overPool++;
      } else expect(a.getY(i)).toBe(y);
    }
    expect(overPool).toBeGreaterThan(0);
    f.dispose();
  });
});
