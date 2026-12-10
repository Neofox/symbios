import type { Color, Mesh, Object3D, ShaderMaterial } from "three";
import { describe, expect, it } from "vitest";
import { sameBody, sameSurface } from "../blocks/store.ts";
import { body, changeBetween, editBetween, fixture, floor, type Fixture, type Setter } from "../blocks/test-fixture.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { lightingFor } from "./daylight.ts";
import { LIQUID_LOOKS } from "./liquid-looks.ts";
import { createWater, waterFalls, waterHorizon, waterRegions, type WaterMeshData } from "./water.ts";

// Volume origin (-4, -2, -4) m, 0.5 m blocks: block (x, y, z) spans world x -4 + x/2, y -2 + y/2.
// Layer 3 is [-0.5, 0] m and layer 4 is [0, 0.5] m.
const wx = (bx: number): number => -4 + bx / 2;
const wy = (by: number): number => -2 + by / 2;

interface Quad {
  readonly x0: number; readonly x1: number; readonly y0: number; readonly y1: number; readonly z0: number; readonly z1: number;
  readonly normal: readonly [number, number, number];
}

function quads(m: WaterMeshData): Quad[] {
  const out: Quad[] = [];
  for (let t = 0; t < m.indices.length; t += 3) {
    const ids = [m.indices[t]!, m.indices[t + 1]!, m.indices[t + 2]!];
    const p = (k: number) => ids.map((i) => m.positions[i * 3 + k]!);
    const [xs, ys, zs] = [p(0), p(1), p(2)];
    const n = ids[0]! * 3;
    out.push({
      x0: Math.min(...xs), x1: Math.max(...xs), y0: Math.min(...ys), y1: Math.max(...ys), z0: Math.min(...zs), z1: Math.max(...zs),
      normal: [m.normals[n]!, m.normals[n + 1]!, m.normals[n + 2]!],
    });
  }
  return out;
}

/**
 * The cells ("x,z" block columns) covered by up-facing surface triangles at world y, merged quads
 * included. Positions are float32, so y is compared as float32: -0.3 m, a level a one-cell pool
 * reaches (plan 5, W1), is not exact.
 */
function topCells(meshes: Iterable<WaterMeshData>, y: number): Set<string> {
  const cells = new Set<string>();
  const f32 = Math.fround(y);
  for (const m of meshes) {
    for (const q of quads(m)) {
      if (q.normal[1] !== 1 || q.y0 !== f32 || q.y1 !== f32) continue;
      // Triangles of a rectangle share its bounding box: rasterise cell centres inside it.
      for (let bx = Math.round((q.x0 + 4) * 2); bx < Math.round((q.x1 + 4) * 2); bx++)
        for (let bz = Math.round((q.z0 + 4) * 2); bz < Math.round((q.z1 + 4) * 2); bz++) cells.add(`${bx},${bz}`);
    }
  }
  return cells;
}

const tops = (f: Fixture, y: number) => topCells(waterRegions(f.ground).values(), y);
const area = (m: WaterMeshData): number => {
  let a = 0;
  for (const q of quads(m)) if (q.normal[1] === 1) a += ((q.x1 - q.x0) * (q.z1 - q.z0)) / 2;
  return a;
};

/** Carve water cells at layer `by` into the floor, set the cells' material to water. */
const carve = (set: Setter, by: number, cells: readonly (readonly [number, number])[]) => {
  for (const [x, z] of cells) set(x, by, z, "water");
};

describe("top faces over the exposed footprint", () => {
  it("follows an irregular shoreline at levelMm / 1000", () => {
    const cells = [[4, 4], [5, 4], [6, 4], [4, 5], [4, 6]] as const;
    const f = fixture((set) => {
      floor(set);
      carve(set, 3, cells);
    }, [body("p1", { x: 4, y: 3, z: 4 }, -300)]);
    expect(tops(f, -0.3)).toEqual(new Set(cells.map(([x, z]) => `${x},${z}`)));
    const meshes = [...waterRegions(f.ground).values()];
    expect(meshes).toHaveLength(1);
    expect(area(meshes[0]!)).toBeCloseTo(5 * 0.25, 9);
  });

  it("draws two same-level disconnected pools as separate surfaces", () => {
    const a = [[4, 4], [5, 4]] as const;
    const b = [[12, 12], [12, 13]] as const;
    const f = fixture((set) => {
      floor(set);
      carve(set, 3, [...a, ...b]);
    }, [body("p1", { x: 4, y: 3, z: 4 }, -300), body("p2", { x: 12, y: 3, z: 12 }, -300)]);
    expect(tops(f, -0.3)).toEqual(new Set([...a, ...b].map(([x, z]) => `${x},${z}`)));
    expect(tops(f, -0.3).has("8,8")).toBe(false);
  });

  it("keeps different levels at their own Y", () => {
    const f = fixture((set) => {
      floor(set);
      carve(set, 3, [[4, 4]]);
      set(10, 3, 10, "water");
      set(10, 4, 10, "water");
    }, [body("a", { x: 4, y: 3, z: 4 }, -300), body("b", { x: 10, y: 3, z: 10 }, 300)]);
    expect(tops(f, -0.3)).toEqual(new Set(["4,4"]));
    expect(tops(f, 0.3)).toEqual(new Set(["10,10"]));
  });

  it("draws water under a bridge at its own Y, deck above untouched", () => {
    const cells = [[4, 4], [5, 4], [6, 4]] as const;
    const f = fixture((set) => {
      floor(set);
      carve(set, 3, cells);
      for (const [x, z] of cells) set(x, 6, z, "plank"); // a deck two blocks above the water
    }, [body("p1", { x: 4, y: 3, z: 4 }, -300)]);
    expect(tops(f, -0.3)).toEqual(new Set(cells.map(([x, z]) => `${x},${z}`)));
    // No surface appears at the deck.
    for (const m of waterRegions(f.ground).values()) for (const q of quads(m)) expect(q.y0).toBeLessThan(wy(6) - 1e-9);
  });

  it("clips a surface that a full solid directly covers", () => {
    const f = fixture((set) => {
      floor(set);
      carve(set, 3, [[8, 8], [9, 8]]);
      set(8, 4, 8, "plank"); // directly over (8,8); the level is exactly the cell top
    }, [body("p1", { x: 8, y: 3, z: 8 }, 0)]);
    expect(tops(f, 0)).toEqual(new Set(["9,8"]));
  });

  it("keeps a surface below a cell top even with solid above it", () => {
    const f = fixture((set) => {
      floor(set);
      carve(set, 3, [[8, 8]]);
      set(8, 4, 8, "plank");
    }, [body("p1", { x: 8, y: 3, z: 8 }, -300)]);
    expect(tops(f, -0.3)).toEqual(new Set(["8,8"]));
  });

  it("skips water below its level's cell and cells a body's level does not reach", () => {
    // Water cells at layers 3 and 4; the level is in layer 4, so only layer 4 carries the surface.
    const f = fixture((set) => {
      floor(set);
      set(5, 3, 5, "water");
      set(5, 4, 5, "water");
    }, [body("p1", { x: 5, y: 3, z: 5 }, 300)]);
    expect(tops(f, 0.3)).toEqual(new Set(["5,5"]));
    expect(tops(f, -0.3).size).toBe(0);
  });

  it("covers a sea with a horizon outside the volume, and no sea without a horizon", () => {
    const sea = fixture((set) => {
      floor(set);
      for (let x = 0; x < 8; x++) for (let z = 0; z < 8; z++) set(x, 4, z, "water");
    }, [body("sea", { x: 0, y: 4, z: 0 }, 375, "sea")]);
    expect(tops(sea, 0.375).size).toBe(64);
    const h = waterHorizon(sea.ground)!;
    expect(h).toBeDefined();
    const all = quads(h);
    expect(all.every((q) => q.y0 === 0.375 && q.normal[1] === 1)).toBe(true);
    expect(Math.min(...all.map((q) => q.x0))).toBeLessThan(-1000);
    expect(Math.max(...all.map((q) => q.x1))).toBeGreaterThan(1000);
    // No quad of the horizon overlaps the volume's footprint.
    for (const q of all) expect(q.x1 <= -4 || q.x0 >= 12 || q.z1 <= -4 || q.z0 >= 12).toBe(true);

    const pond = fixture((set) => {
      floor(set);
      set(5, 3, 5, "water");
    }, [body("p1", { x: 5, y: 3, z: 5 }, -300)]);
    expect(waterHorizon(pond.ground)).toBeUndefined();
  });
});

describe("falls", () => {
  // An upper pool at layer 5 (level 1 m) beside the lip cell (4,5,4), draining toward +x into a
  // lower pool at layer 3 (level -0.3 m) at (5,3,4).
  const f = fixture((set) => {
    floor(set);
    set(4, 4, 4, "stone");
    set(4, 5, 4, "water");
    set(5, 3, 4, "water");
  }, [
    body("low", { x: 5, y: 3, z: 4 }, -300),
    body("up", { x: 4, y: 5, z: 4 }, 1000, "pool", [{ at: { x: 4, y: 5, z: 4 }, to: "low" }]),
  ]);

  it("draws one static sheet from the lip's level to the downstream level", () => {
    expect([...waterRegions(f.ground).values()].flatMap(quads).filter((q) => q.normal[1] === 0)).toEqual([]);
    const sheets = quads(waterFalls(f.ground)!).filter((q) => q.normal[1] === 0);
    expect(sheets.length).toBeGreaterThan(0);
    for (const q of sheets) {
      expect(q.normal).toEqual([1, 0, 0]);
      expect(q.y0).toBe(Math.fround(-0.3));
      expect(q.y1).toBe(1);
      expect(q.z0).toBe(wz(4));
      expect(q.z1).toBe(wz(5));
      // One voxel (an eighth of a block) outside the lip's face.
      expect(q.x0).toBeCloseTo(wx(5) + 0.5 / 8, 9);
    }
  });

  it("rejects a fall whose target is not a body, so the viewer resyncs instead of drawing it", () => {
    expect(() =>
      fixture((set) => {
        floor(set);
        set(4, 5, 4, "water");
      }, [body("up", { x: 4, y: 5, z: 4 }, 1000, "pool", [{ at: { x: 4, y: 5, z: 4 }, to: "gone" }])]),
    ).toThrow(/targets unknown body "gone"/);
  });
});
const wz = wx;

describe("the water look", () => {
  const rig = createWater();
  const material = rig.material;
  it("is a flat translucent blue surface with no time, waves, reflection or refraction", () => {
    expect(material.transparent).toBe(true);
    expect(material.depthWrite).toBe(false);
    expect(LIQUID_LOOKS.water!.opacity).toBe(192 / 255);
    expect(material.uniforms.uOpacity!.value).toBe(192 / 255);
    const c = material.uniforms.uColor!.value as Color;
    expect(c.getHex()).toBe((28 << 16) | (191 << 8) | 255);
    expect(Object.keys(material.uniforms).some((k) => /time/i.test(k))).toBe(false);
    const src = `${material.vertexShader}\n${material.fragmentShader}`;
    for (const banned of [/uTime/, /\bsin\s*\(/, /refract/i, /reflect/i, /wave/i, /sampler2D/, /texture2D/, /normalMap/i]) expect(src).not.toMatch(banned);
    expect(material.fragmentShader).toContain("length(uAmbient.rg)");
    expect(material.fragmentShader).toContain("dot(vNormal, uKeyDir) * 0.5 + 0.5");
  });

  it("neither casts nor receives shadows", () => {
    const f = fixture((set) => {
      floor(set);
      set(5, 3, 5, "water");
    }, [body("p1", { x: 5, y: 3, z: 5 }, -300)]);
    rig.apply(f.ground);
    const meshes = rig.group.children.filter((o): o is Mesh => (o as Mesh).isMesh);
    expect(meshes.length).toBe(1);
    for (const m of meshes) {
      expect(m.castShadow).toBe(false);
      expect(m.receiveShadow).toBe(false);
      expect(m.material).toBe(material as ShaderMaterial);
    }
  });
});

describe("incremental updates", () => {
  // 80 x 16 x 16 blocks: five chunks along x, so two 4-chunk render regions.
  const size = { x: 80, y: 16, z: 16 };
  const make = () => fixture((set) => {
    floor(set, size);
    set(4, 3, 4, "water");
    set(70, 3, 4, "water");
  }, [body("a", { x: 4, y: 3, z: 4 }, -300), body("b", { x: 70, y: 3, z: 4 }, -300)], size);
  const pub = (prev: Fixture, next: Fixture, changedChunks: number[], changedBodies: string[]): BlockPublication => ({
    kind: "edit", store: next.store, previous: prev.store, changedChunks, changedBodies, changedCells: undefined, cellBodies: undefined, changedScenery: [],
  });

  it("replaces only the regions an edit touches", () => {
    const a = make();
    const rig = createWater();
    rig.apply(a.ground);
    const before = rig.group.children.slice();
    expect(before).toHaveLength(2);
    // A new pool in region 0 only: bodies a (region 0) is unchanged, b is untouched.
    const b = fixture((set) => {
      floor(set, size);
      set(4, 3, 4, "water");
      set(5, 3, 4, "water");
      set(70, 3, 4, "water");
    }, [body("a", { x: 4, y: 3, z: 4 }, -300), body("b", { x: 70, y: 3, z: 4 }, -300)], size);
    // chunk 0 holds x 0..15
    rig.apply(a.ground.update(pub(a, b, [0], [])), pub(a, b, [0], []));
    const after = rig.group.children.slice();
    expect(after).toHaveLength(2);
    expect(after.filter((o) => before.includes(o))).toHaveLength(1);
    expect(rig.stats.regionsBuilt).toBeLessThan(2 + 2);
    rig.dispose();
  });

  it("an edit that touches no chunk (a clear) builds no region and keeps every mesh", () => {
    const a = make();
    const rig = createWater();
    rig.apply(a.ground);
    const before = rig.group.children.slice();
    const nothing = { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [] };
    const store = a.store.applyChange(nothing, a.store.eventCursor + 1).store;
    const p: BlockPublication = { kind: "edit", store, previous: a.store, changedChunks: [], changedBodies: [], changedCells: [], cellBodies: [], changedScenery: [] };
    rig.apply(a.ground.update(p), p);
    expect(rig.stats.regionsBuilt).toBe(0);
    expect(rig.group.children).toEqual(before);
    rig.dispose();
  });

  it("drops the meshes of a region whose water is gone", () => {
    const a = make();
    const rig = createWater();
    rig.apply(a.ground);
    const b = fixture((set) => floor(set, size), [], size);
    const p = pub(a, b, [0, 4], ["a", "b"]);
    rig.apply(a.ground.update(p), p);
    expect(rig.group.children).toHaveLength(0);
    rig.dispose();
  });
});

describe("surfaces in place (plan 5, V2)", () => {
  const named = (rig: { group: { children: Object3D[] } }, id: string): Mesh[] =>
    rig.group.children.filter((o): o is Mesh => (o as Mesh).isMesh && o.name.startsWith("water_region_") && o.name.endsWith(`_${id}`));

  // A sea along x 0..7 and a 16-cell pool, both in layer 4 (0 to 500 mm), in one render region.
  const pond = (levelMm: number) => fixture((set) => {
    floor(set);
    for (let x = 0; x < 8; x++) for (let z = 0; z < 32; z++) set(x, 4, z, "water");
    for (let x = 16; x < 20; x++) for (let z = 16; z < 20; z++) set(x, 4, z, "water");
  }, [body("p1", { x: 16, y: 4, z: 16 }, levelMm), body("sea", { x: 0, y: 4, z: 0 }, 375, "sea")]);

  it("a level-only change moves the surface in place", () => {
    const before = pond(200);
    const rig = createWater();
    rig.apply(before.ground);
    const children = rig.group.children.slice();
    expect(children.map((o) => o.name).sort()).toEqual(["water_horizon", "water_region_0_p1", "water_region_0_sea"]);
    const [pool] = named(rig, "p1");
    const sea = named(rig, "sea")[0]!;

    const up = editBetween(before, pond(300));
    expect(up.change.cells).toEqual([]);
    expect(up.pub.changedBodies).toEqual(["p1"]);
    rig.apply(up.ground, up.pub);
    expect(rig.stats.regionsBuilt).toBe(0);
    expect(rig.stats.moved).toBe(1);
    expect(rig.group.children).toHaveLength(children.length);
    for (const o of children) expect(rig.group.children).toContain(o); // the same meshes, the horizon too
    expect(pool!.position.y).toBeCloseTo(0.1, 9); // (300 - 200) mm
    expect(sea.position.y).toBe(0);
    const y = pool!.geometry.getAttribute("position").getY(0) + pool!.position.y;
    expect(y).toBeCloseTo(0.3, 6);

    // Back to the level its geometry was built at: the offset is absolute, so it returns to 0.
    const seq = up.pub.store.eventCursor + 1;
    const applied = up.pub.store.applyChange(changeBetween(pond(300), pond(200), { seq }), seq);
    const pub: BlockPublication = { kind: "edit", previous: up.pub.store, ...applied };
    rig.apply(up.ground.update(pub), pub);
    expect(rig.stats.regionsBuilt).toBe(0);
    expect(pool!.position.y).toBe(0);
    rig.dispose();
  });

  it("a level that reaches another surface layer rebuilds its regions instead", () => {
    // 500 mm is the top of layer 4: a solid directly above would now cover the cell.
    const before = pond(200);
    const rig = createWater();
    rig.apply(before.ground);
    const [pool] = named(rig, "p1");
    const { pub, ground } = editBetween(before, pond(500));
    rig.apply(ground, pub);
    expect(rig.stats.regionsBuilt).toBe(1);
    expect(rig.stats.moved).toBe(0);
    const [rebuilt] = named(rig, "p1");
    expect(rebuilt).not.toBe(pool);
    expect(rebuilt!.position.y).toBe(0);
    expect(rebuilt!.geometry.getAttribute("position").getY(0)).toBeCloseTo(0.5, 6);
    rig.dispose();
  });

  it("a cell change rebuilds only the regions it touches", () => {
    // 80 x 16 x 16 blocks: two render regions along x. Pool a (region 0) spreads one cell at its
    // level; pool b (region 1) is untouched.
    const size = { x: 80, y: 16, z: 16 };
    const world = (spread: boolean) => fixture((set) => {
      floor(set, size);
      set(4, 3, 4, "water");
      if (spread) set(5, 3, 4, "water");
      set(70, 3, 4, "water");
    }, [body("a", { x: 4, y: 3, z: 4 }, -300), body("b", { x: 70, y: 3, z: 4 }, -300)], size);
    const before = world(false);
    const rig = createWater();
    rig.apply(before.ground);
    const [a] = named(rig, "a");
    const [b] = named(rig, "b");
    const { change, pub, ground } = editBetween(before, world(true));
    expect(change.cells.map((c) => c.body)).toEqual(["a"]);
    expect(change.bodies.map((w) => [w.id, w.levelMm])).toEqual([["a", -300]]); // its volume only
    rig.apply(ground, pub);
    expect(rig.stats.regionsBuilt).toBe(1);
    expect(named(rig, "b")).toEqual([b]);
    expect(named(rig, "a")).toHaveLength(1);
    expect(named(rig, "a")[0]).not.toBe(a);
    const meshes = rig.group.children.map((o) => {
      const g = (o as Mesh).geometry;
      return { positions: g.getAttribute("position").array as Float32Array, normals: g.getAttribute("normal").array as Float32Array, indices: g.getIndex()!.array as Uint32Array };
    });
    expect(topCells(meshes, -0.3)).toEqual(new Set(["4,4", "5,4", "70,4"]));
    rig.dispose();
  });

  it("a volume-only change rebuilds nothing", () => {
    const before = pond(200);
    const rig = createWater();
    rig.apply(before.ground);
    const children = rig.group.children.slice();
    const p1 = before.store.waterBody("p1")!;
    const fuller = { ...structuredClone(p1), volumeLiters: p1.volumeLiters! + 1 }; // 16 cells: still 200 mm
    expect(sameBody(p1, fuller)).toBe(false);
    expect(sameSurface(p1, fuller)).toBe(true);
    const applied = before.store.applyChange({ cells: [], wet: [], bodies: [fuller], removedBodies: [], chunks: [], scenery: [] }, 1);
    const pub: BlockPublication = { kind: "edit", previous: before.store, ...applied };
    expect(pub.changedBodies).toEqual(["p1"]);
    rig.apply(before.ground.update(pub), pub);
    expect(rig.stats.regionsBuilt).toBe(0);
    expect(rig.stats.moved).toBe(0);
    expect(rig.group.children).toEqual(children);
    for (const o of children) expect(o.position.y).toBe(0);
    rig.dispose();
  });
});

describe("lighting", () => {
  it("follows the shared key direction and ambient colour", () => {
    const rig = createWater();
    const l = lightingFor(0.5, 1);
    rig.update(l);
    const u = rig.material.uniforms;
    expect((u.uKeyDir!.value as { toArray(): number[] }).toArray().map((v) => +v.toFixed(6))).toEqual(l.keyDir.map((v) => +v.toFixed(6)));
    expect((u.uAmbient!.value as Color).getHex()).not.toBe(0);
  });
});
