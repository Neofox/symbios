// The stamp phase of convertIsland (island-blocks.ts stampTemplates) on small synthetic volumes: foundations,
// water, and the rule that a stamp never covers an open face of a ground block outside its columns.
import { describe, expect, it } from "vitest";
import type { BlockTemplate, Stamp, TemplateCell } from "../../../../../assets/source/terrain/templates/template.ts";
import { stampTemplates, type StampTarget, type StampWrites } from "./island-blocks.ts";

const slugs = ["air", "water", "stone", "dirt", "cobble"];
const [AIR, WATER, STONE, DIRT, COBBLE] = [0, 1, 2, 3, 4];
const X = 8, Y = 10, Z = 8;

/**
 * An 8 × 10 × 8 volume: each column x + 8·z is stone up to `tops` (default 3), with dirt on top, and
 * water from the ground to layer `water` where given.
 */
function volume(tops: Record<number, number> = {}, water: Record<number, number> = {}): StampTarget & { cells: Uint8Array } {
  const cells = new Uint8Array(X * Y * Z);
  const at = (x: number, y: number, z: number) => x + X * (z + Z * y);
  const top = new Int16Array(X * Z), waterTop = new Int16Array(X * Z).fill(-1), bodyOf = new Int16Array(X * Z).fill(-1);
  for (let z = 0; z < Z; z++)
    for (let x = 0; x < X; x++) {
      const col = x + X * z;
      top[col] = tops[col] ?? 3;
      for (let y = 0; y <= top[col]!; y++) cells[at(x, y, z)] = y === top[col] ? DIRT : STONE;
      if (water[col] !== undefined) {
        waterTop[col] = water[col]!;
        bodyOf[col] = 0;
        for (let y = top[col]! + 1; y <= water[col]!; y++) cells[at(x, y, z)] = WATER;
      }
    }
  const inVolume = (x: number, y: number, z: number) => x >= 0 && y >= 0 && z >= 0 && x < X && y < Y && z < Z;
  return {
    cells, X, slugs, WATER, top, waterTop, bodyOf, inVolume,
    solid: [false, false, true, true, true],
    ground: [false, false, true, true, false],
    plankTop: new Int16Array(X * Z).fill(-1),
    get: (x, y, z) => (inVolume(x, y, z) ? cells[at(x, y, z)]! : AIR),
    set: (x, y, z, m) => void (cells[at(x, y, z)] = m),
  };
}

const col = (x: number, z: number) => x + X * z;

/** A template of cobble blocks, `cells` as [x, y, z] in its own frame. */
function template(w: number, h: number, d: number, cells: [number, number, number][]): BlockTemplate {
  return { id: "test", size: { w, h, d }, cells: cells.map(([x, y, z]): TemplateCell => ({ x, y, z, material: "cobble" })), objects: [] };
}

/** A full w × h × d box of cobble. */
const block = (w: number, h: number, d: number) => {
  const cells: [number, number, number][] = [];
  for (let y = 0; y < h; y++) for (let z = 0; z < d; z++) for (let x = 0; x < w; x++) cells.push([x, y, z]);
  return template(w, h, d, cells);
};

/** The open faces (air or water beside them) of every ground block outside the box x0..x1 × z0..z1. */
function openFaces(v: ReturnType<typeof volume>, x0: number, x1: number, z0: number, z1: number): string[] {
  const out: string[] = [];
  for (let z = 0; z < Z; z++)
    for (let x = 0; x < X; x++) {
      if (x >= x0 && x <= x1 && z >= z0 && z <= z1) continue;
      for (let y = 0; y < Y; y++) {
        if (!v.ground[v.get(x, y, z)]) continue;
        for (const [dx, dy, dz] of [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]] as const)
          if (v.inVolume(x + dx, y + dy, z + dz) && !v.solid[v.get(x + dx, y + dy, z + dz)]) out.push(`${x},${y},${z}+${dx},${dy},${dz}`);
      }
    }
  return out;
}

describe("stampTemplates", () => {
  it("stamps on flat ground in full, with no foundation", () => {
    const v = volume();
    const s: Stamp = { template: block(2, 2, 2), anchor: { x: 3, y: 4, z: 3 }, rotation: 0, foundation: "stone" };
    expect(stampTemplates(v, [s]).map((w) => w.left)).toEqual([[]]);
    for (const [x, z] of [[3, 3], [4, 3], [3, 4], [4, 4]] as const) expect([v.get(x, 4, z), v.get(x, 5, z), v.get(x, 6, z)]).toEqual([COBBLE, COBBLE, AIR]);
  });

  it("fills the foundation under the base layer where the ground falls away", () => {
    // A step down to layer 1 from x 4 east: the stamp's east column stands over it.
    const step: Record<number, number> = {};
    for (let z = 0; z < Z; z++) for (let x = 4; x < X; x++) step[col(x, z)] = 1;
    const v = volume(step);
    expect(stampTemplates(v, [{ template: block(2, 1, 1), anchor: { x: 3, y: 4, z: 3 }, rotation: 0, foundation: "stone" }]).map((w) => w.left)).toEqual([[]]);
    expect([2, 3, 4].map((y) => v.get(4, y, 3))).toEqual([STONE, STONE, COBBLE]);
    expect([4, 5].map((y) => v.get(3, y, 3))).toEqual([COBBLE, AIR]);
    // A pit under the middle of a 3 × 3 stamp is filled: its sides are the stamp's own columns.
    const pit = volume({ [col(3, 3)]: 1 });
    expect(stampTemplates(pit, [{ template: block(3, 1, 3), anchor: { x: 2, y: 4, z: 2 }, rotation: 0, foundation: "stone" }]).map((w) => w.left)).toEqual([[]]);
    expect([2, 3, 4].map((y) => pit.get(3, y, 3))).toEqual([STONE, STONE, COBBLE]);
  });

  it("leaves out a block that would cover an open face of higher ground outside, and every block above it", () => {
    // Ground of layer 4 west of the stamp, at x 2: its block at layer 4 has an open east face at (3, 4, 3).
    const v = volume({ [col(2, 3)]: 4, [col(2, 4)]: 4 });
    const before = openFaces(v, 3, 4, 3, 4);
    const [{ kept, left }] = stampTemplates(v, [{ template: block(2, 3, 2), anchor: { x: 3, y: 4, z: 3 }, rotation: 0, foundation: "stone" }]) as [StampWrites];
    expect(left.map((w) => `${w.x},${w.y},${w.z}`).sort()).toEqual(["3,4,3", "3,4,4", "3,5,3", "3,5,4", "3,6,3", "3,6,4"]);
    expect(kept.map((w) => `${w.x},${w.y},${w.z}`).sort()).toEqual(["4,4,3", "4,4,4", "4,5,3", "4,5,4", "4,6,3", "4,6,4"]);
    expect([4, 5, 6].map((y) => v.get(3, y, 3))).toEqual([AIR, AIR, AIR]);
    expect([4, 5, 6].map((y) => v.get(4, y, 3))).toEqual([COBBLE, COBBLE, COBBLE]);
    expect(openFaces(v, 3, 4, 3, 4)).toEqual(before);
  });

  it("leaves out a foundation block beside higher ground outside, and the column above it", () => {
    // The stamp's east column falls to layer 1; ground east of it, at x 5, stands at 3.
    const v = volume({ [col(4, 3)]: 1 });
    const before = openFaces(v, 3, 4, 3, 3);
    const [{ left }] = stampTemplates(v, [{ template: block(2, 2, 1), anchor: { x: 3, y: 4, z: 3 }, rotation: 0, foundation: "stone" }]) as [StampWrites];
    expect(left.map((w) => `${w.x},${w.y},${w.z}`).sort()).toEqual(["4,2,3", "4,3,3", "4,4,3", "4,5,3"]);
    expect([2, 3, 4, 5].map((y) => v.get(4, y, 3))).toEqual([AIR, AIR, AIR, AIR]);
    expect(openFaces(v, 3, 4, 3, 3)).toEqual(before);
  });

  it("displaces water from the bottom, and leaves a column whose low block is left out as water", () => {
    // Sea over ground of layer 1 up to layer 4, and a shelf of ground at layer 2 west of the stamp.
    const sea: Record<number, number> = {};
    const tops: Record<number, number> = {};
    for (let z = 0; z < Z; z++)
      for (let x = 0; x < X; x++) {
        sea[col(x, z)] = 4;
        tops[col(x, z)] = x === 2 ? 2 : 1;
      }
    const v = volume(tops, sea);
    const before = openFaces(v, 3, 4, 3, 3);
    const [{ left }] = stampTemplates(v, [{ template: block(2, 5, 1), anchor: { x: 3, y: 2, z: 3 }, rotation: 0, foundation: "stone" }]) as [StampWrites];
    // (3, 2, 3) would cover the shelf's east face; its whole column stays sea.
    expect(left.every((w) => w.x === 3)).toBe(true);
    expect([2, 3, 4].map((y) => v.get(3, y, 3))).toEqual([WATER, WATER, WATER]);
    expect([v.top[col(3, 3)], v.bodyOf[col(3, 3)]]).toEqual([1, 0]);
    // The east column fills from the ground through the water's top and leaves the body.
    expect([2, 3, 4, 5, 6].map((y) => v.get(4, y, 3))).toEqual([COBBLE, COBBLE, COBBLE, COBBLE, COBBLE]);
    expect([v.top[col(4, 3)], v.waterTop[col(4, 3)], v.bodyOf[col(4, 3)]]).toEqual([4, -1, -1]);
    expect(openFaces(v, 3, 4, 3, 3)).toEqual(before);
  });

  it("does not depend on the stamps' order", () => {
    const tops = { [col(1, 3)]: 5, [col(5, 3)]: 1 };
    const a: Stamp = { template: block(2, 2, 1), anchor: { x: 2, y: 4, z: 3 }, rotation: 0, foundation: "stone" };
    const b: Stamp = { template: block(2, 2, 1), anchor: { x: 4, y: 4, z: 3 }, rotation: 0, foundation: "stone" };
    const one = volume(tops), two = volume(tops);
    const l1 = stampTemplates(one, [a, b]);
    const l2 = stampTemplates(two, [b, a]);
    expect(one.cells).toEqual(two.cells);
    expect([l1[0], l1[1]]).toEqual([l2[1], l2[0]]);
  });

  it("refuses stamps that share columns", () => {
    const s: Stamp = { template: block(2, 1, 2), anchor: { x: 3, y: 4, z: 3 }, rotation: 0 };
    expect(() => stampTemplates(volume(), [s, { ...s, anchor: { x: 4, y: 4, z: 4 } }])).toThrow(/share columns/);
  });
});
