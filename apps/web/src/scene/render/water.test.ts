import { type Color, type Mesh, type Object3D, Raycaster, type ShaderMaterial, Vector3 } from "three";
import { describe, expect, it } from "vitest";
import { sameBody, sameSurface } from "../blocks/store.ts";
import type { Ground } from "../blocks/ground.ts";
import { body, changeBetween, editBetween, fixture, floor, type Fixture, type Setter } from "../blocks/test-fixture.ts";
import type { BlockPublication } from "../blocks/sync.ts";
import { lightingFor } from "./daylight.ts";
import { ICE_LOOK, LIQUID_LOOKS, liquidLook } from "./liquid-looks.ts";
import { AIR_PARS } from "./air.ts";
import { LIGHTS_PARS } from "./aurora.ts";
import { CLOUD_PARS } from "./clouds.ts";
import { createWater, waterHorizon, waterRegions, type WaterMeshData } from "./water.ts";

// Volume origin (-4, -2, -4) m, 0.5 m blocks: block (x, y, z) spans world x -4 + x/2, y -2 + y/2.
// Layer 3 is [-0.5, 0] m and layer 4 is [0, 0.5] m.
const wy = (by: number): number => -2 + by / 2;

interface Quad {
  readonly x0: number; readonly x1: number; readonly y0: number; readonly y1: number; readonly z0: number; readonly z1: number;
  readonly normal: readonly [number, number, number];
}

type SurfaceGeometry = Pick<WaterMeshData, "positions" | "normals" | "indices">;

function quads(m: SurfaceGeometry): Quad[] {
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
function topCells(meshes: Iterable<SurfaceGeometry>, y: number): Set<string> {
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

  it("hides the sea floor toward the edge of the volume, less far in a small world, and changes no other water", () => {
    const water = createWater();
    const uniforms = () => (water.material as ShaderMaterial).uniforms;
    const sea = fixture((set) => {
      floor(set);
      for (let x = 0; x < 8; x++) for (let z = 0; z < 8; z++) set(x, 4, z, "water");
    }, [body("sea", { x: 0, y: 4, z: 0 }, 375, "sea")]);
    water.apply(sea.ground);
    expect(uniforms().uSeaLevel!.value).toBe(0.375);
    expect(uniforms().uSeaEdge!.value.toArray()).toEqual([-4, -4, 12, 12]);
    expect(uniforms().uSeaFade!.value).toBeCloseTo(0.12 * 16);
    const pond = fixture((set) => {
      floor(set);
      set(5, 3, 5, "water");
    }, [body("p1", { x: 5, y: 3, z: 5 }, -300)]);
    water.apply(pond.ground);
    expect(uniforms().uSeaLevel!.value).toBe(-Infinity);
    water.dispose();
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


describe("picking drawn water", () => {
  const down = (x: number, z: number) => new Raycaster(new Vector3(x, 2, z), new Vector3(0, -1, 0));
  it("picks the cell of a merged surface, respecting the distance to a deck and dropped bodies", () => {
    const rig = createWater();
    const sea = fixture(set => {
      floor(set);
      for (let x = 8; x < 12; x++) set(x, 4, 8, "water");
    }, [body("sea", { x: 8, y: 4, z: 8 }, 375, "sea")]);
    const ray = down(1.75, 0.25);
    rig.apply(sea.ground);
    expect(rig.pick(ray)).toEqual({ target: { x: 11, y: 4, z: 8 }, distance: 1.625 });
    expect(rig.pick(down(2, 0.25))?.target).toEqual({ x: 11, y: 4, z: 8 }); // outer edge
    expect(rig.pick(ray, 1.5)).toBeUndefined();
    expect(rig.pick(down(1.75, 0.75))).toBeUndefined();
    expect(rig.pick(down(-5, 1))?.target).toBe("sea");
    rig.apply(fixture(set => floor(set), []).ground);
    expect(rig.pick(ray)).toBeUndefined();
    expect(rig.pick(down(-5, 1))).toBeUndefined();
    rig.dispose();
  });
  it("picks the source layer even where an open hole is drawn lower than the bottom of its block", () => {
    const rig = createWater();
    const ice = fixture(set => {
      floor(set);
      for (let x = 8; x < 11; x++) set(x, 4, 8, "water");
    }, [{ ...body("p1", { x: 8, y: 4, z: 8 }, 80), frozen: true, holes: [{ x: 9, y: 4, z: 8 }] }]);
    rig.apply(ice.ground);
    const hole = { x: 9, y: 4, z: 8 };
    expect(rig.pick(down(0.75, 0.25))?.target).toEqual(hole);
    expect(rig.pick(down(0.25, 0.25))?.target).toEqual({ ...hole, x: 8 });
    expect(rig.pick(new Raycaster(new Vector3(0.75, 0, 0.25), new Vector3(1, 0, 0)))?.target).toEqual(hole);
    rig.dispose();
  });
});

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
    // What moves over it are the clouds' shadow, and on rare days mist, a rainbow and the mirrored northern lights.
    let src = `${material.vertexShader}\n${material.fragmentShader}`;
    for (const part of [CLOUD_PARS, AIR_PARS, LIGHTS_PARS]) {
      expect(src).toContain(part);
      src = src.replace(part, "");
    }
    for (const banned of [/uTime/, /\bsin\s*\(/, /refract/i, /reflect/i, /wave/i, /sampler2D/, /texture2D/, /normalMap/i]) expect(src).not.toMatch(banned);
    expect(material.fragmentShader).toContain("uColor * uLight");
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

describe("frozen bodies (W2.1)", () => {
  const pool = () => fixture((set) => {
    floor(set);
    for (let x = 16; x < 20; x++) for (let z = 16; z < 20; z++) set(x, 4, z, "water");
  }, [body("p1", { x: 16, y: 4, z: 16 }, 200)]);
  const p1 = (rig: { group: { children: Object3D[] } }): Mesh[] =>
    rig.group.children.filter((o): o is Mesh => (o as Mesh).isMesh && o.name.startsWith("water_region_") && o.name.endsWith("_p1"));
  const edit = (f: Fixture, frozen: boolean): BlockPublication => {
    const { frozen: _, ...rest } = structuredClone(f.store.waterBody("p1")!);
    const applied = f.store.applyChange({ cells: [], wet: [], bodies: [frozen ? { ...rest, frozen: true } : rest], removedBodies: [], chunks: [], scenery: [] }, frozen ? 1 : 2);
    return { kind: "edit", previous: f.store, ...applied };
  };
  const hex = (c: readonly [number, number, number]) => (c[0] << 16) | (c[1] << 8) | c[2];

  it("draws a frozen body in the ice look and swaps its mesh when it freezes and thaws", () => {
    const start = pool();
    const rig = createWater();
    rig.apply(start.ground);
    const [water] = p1(rig);
    expect((water!.material as ShaderMaterial).uniforms.uOpacity!.value).toBe(192 / 255);
    const freeze = edit(start, true);
    expect(freeze.changedBodies).toEqual(["p1"]);
    const iced = start.ground.update(freeze);
    rig.apply(iced, freeze);
    expect(p1(rig)).toHaveLength(1);
    const [ice] = p1(rig);
    expect(ice).not.toBe(water);
    const m = ice!.material as ShaderMaterial;
    expect(m.uniforms.uOpacity!.value).toBe(ICE_LOOK.opacity);
    expect((m.uniforms.uColor!.value as Color).getHex()).toBe(hex(ICE_LOOK.color.map(Math.round) as unknown as [number, number, number]));
    const thaw = edit({ ...start, store: freeze.store } as Fixture, false);
    rig.apply(iced.update({ ...thaw, previous: freeze.store }), { ...thaw, previous: freeze.store });
    expect(p1(rig)).toHaveLength(1);
    expect((p1(rig)[0]!.material as ShaderMaterial).uniforms.uOpacity!.value).toBe(192 / 255);
    rig.dispose();
  });

  it("draws a hole as open water a little below the ice, with cut sides, and closes it", () => {
    const start = pool();
    const rig = createWater();
    rig.apply(start.ground);
    const change = (from: Ground, holes: { x: number; y: number; z: number }[] | undefined, seq: number) => {
      const { frozen: _f, holes: _h, ...rest } = structuredClone(from.store.waterBody("p1")!);
      const publication: BlockPublication = { kind: "edit", previous: from.store, ...from.store.applyChange({ cells: [], wet: [], bodies: [{ ...rest, frozen: true, ...(holes && { holes }) }], removedBodies: [], chunks: [], scenery: [] }, seq) };
      const next = from.update(publication);
      rig.apply(next, publication);
      return next;
    };
    const open = () => rig.group.children.filter((o): o is Mesh => o.name.endsWith("_p1_holes"));
    const area = (m: Mesh) => m.geometry.index!.count;
    const iced = change(start.ground, undefined, 1);
    const closed = area(p1(rig)[0]!);
    expect(open()).toHaveLength(0);
    const holed = change(iced, [{ x: 17, y: 4, z: 17 }], 2);
    expect(open()).toHaveLength(1);
    expect((open()[0]!.material as ShaderMaterial).uniforms.uOpacity!.value).toBe(192 / 255);
    expect((p1(rig)[0]!.material as ShaderMaterial).uniforms.uOpacity!.value).toBe(ICE_LOOK.opacity);
    const at = open()[0]!.geometry.getAttribute("position");
    expect(at.count).toBe(4);
    expect(at.getY(0)).toBeCloseTo(0.2 - 0.12);
    expect(area(p1(rig)[0]!)).toBeGreaterThan(closed + 4 * 6 - 1); // the four sides, and more tops around the gap
    change(holed, undefined, 3);
    expect(open()).toHaveLength(0);
    expect(area(p1(rig)[0]!)).toBe(closed);
    rig.dispose();
  });

  describe("snow on ice", () => {
    const frozenPool = () => {
      const start = pool();
      const f = edit(start, true);
      return { start, f, ground: start.ground.update(f) };
    };
    const snowAt = (store: Fixture["store"], level: 0 | 1 | 2, seq: number): BlockPublication => {
      const applied = store.applyChange({ cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [], snow: [{ x: 16, z: 16, level }] }, seq);
      return { kind: "edit", previous: store, ...applied };
    };
    const colourOf = (rig: Rig): number => ((p1(rig)[0]!.material as ShaderMaterial).uniforms.uColor!.value as Color).getHex();
    const look = (level: 0 | 1 | 2) => hex(liquidLook("water", true, level).color.map(Math.round) as unknown as [number, number, number]);

    it("whitens the ice of a pool whose patch carries snow, more at level 2 than at level 1", () => {
      const { f, ground } = frozenPool();
      const rig = createWater();
      rig.apply(ground);
      expect(colourOf(rig)).toBe(look(0));
      const dust = snowAt(f.store, 1, 3);
      const g1 = ground.update(dust);
      rig.apply(g1, dust);
      expect(colourOf(rig)).toBe(look(1));
      const deep = snowAt(dust.store, 2, 4);
      const g2 = g1.update(deep);
      rig.apply(g2, deep);
      expect(colourOf(rig)).toBe(look(2));
      expect(look(1)).not.toBe(look(0));
      expect(look(2)).not.toBe(look(1));
      const thaw = snowAt(deep.store, 0, 5);
      rig.apply(g2.update(thaw), thaw);
      expect(colourOf(rig)).toBe(look(0));
      rig.dispose();
    });

    it("leaves open water and an unfrozen pool under snow in their own look", () => {
      const start = pool();
      const snow = snowAt(start.store, 2, 1);
      const rig = createWater();
      rig.apply(start.ground.update(snow), snow);
      expect(((p1(rig)[0]!.material as ShaderMaterial).uniforms.uOpacity!.value)).toBe(192 / 255);
      expect(colourOf(rig)).toBe(hex(LIQUID_LOOKS.water!.color.map(Math.round) as unknown as [number, number, number]));
      rig.dispose();
    });
  });
});

type Rig = ReturnType<typeof createWater>;
const meshesOf = (rig: Rig): Mesh[] => rig.group.children.filter((o): o is Mesh => (o as Mesh).isMesh && o.name.startsWith("water_region_"));
/** Each drawn mesh's name and its up-facing quads' world positions, its offset included, sorted. */
const snapshot = (rig: Rig): string[] =>
  meshesOf(rig).map((m) => {
    const p = m.geometry.getAttribute("position").array as Float32Array;
    const ys: number[] = [];
    for (let i = 0; i < p.length; i += 3) ys.push(p[i]!, Math.fround(p[i + 1]! + m.position.y), p[i + 2]!);
    return `${m.name}: ${ys.join(",")}`;
  }).sort();
/** What a fresh rig draws for `ground`, as `snapshot` gives it. */
const fresh = (ground: Fixture["ground"]): string[] => {
  const rig = createWater();
  rig.apply(ground);
  const out = snapshot(rig);
  rig.dispose();
  return out;
};

describe("every exposed column draws (final review I1)", () => {
  /** The block columns ("x,z") the rig draws for body `id`, at any height, with each one's world y. */
  const drawn = (rig: Rig, id: string): Map<string, number> => {
    const out = new Map<string, number>();
    for (const m of meshesOf(rig)) {
      if (!m.name.endsWith(`_${id}`) && !m.name.endsWith(`_${id}_capped`)) continue;
      const data = { positions: m.geometry.getAttribute("position").array as Float32Array, normals: m.geometry.getAttribute("normal").array as Float32Array, indices: m.geometry.getIndex()!.array as Uint32Array };
      for (const q of quads(data)) {
        if (q.normal[1] !== 1) continue;
        for (let bx = Math.round((q.x0 + 4) * 2); bx < Math.round((q.x1 + 4) * 2); bx++)
          for (let bz = Math.round((q.z0 + 4) * 2); bz < Math.round((q.z1 + 4) * 2); bz++) out.set(`${bx},${bz}`, +(q.y0 + m.position.y).toFixed(4));
      }
    }
    return out;
  };
  /**
   * The oracle, from cells and labels only: each column's top cell of body `id` (the cell above is
   * not the body's) draws at min(level, that cell's top), unless a solid directly above covers a
   * surface at the cell's top.
   */
  const exposed = (f: { ground: Fixture["ground"] }, id: string): Map<string, number> => {
    const g = f.ground, s = g.store.volume.size;
    const level = g.store.waterBody(id)!.levelMm;
    const out = new Map<string, number>();
    for (let x = 0; x < s.x; x++)
      for (let z = 0; z < s.z; z++)
        for (let y = 0; y < s.y; y++) {
          if (g.waterAtCell({ x, y, z })?.id !== id || g.waterAtCell({ x, y: y + 1, z })?.id === id) continue;
          const top = -2000 + (y + 1) * 500;
          const h = Math.min(level, top);
          if (h >= top && g.solidAt({ x, y: y + 1, z })) continue;
          out.set(`${x},${z}`, h / 1000);
        }
    return out;
  };

  // A one-cell pool on stone, layer 4 (0 to 500 mm), walled in layer 4.
  const brim = (level: number) => fixture((set) => {
    floor(set);
    for (let x = 4; x <= 6; x++) for (let z = 4; z <= 6; z++) set(x, 4, z, "stone");
    set(5, 4, 5, "water");
  }, [body("wb_p", { x: 5, y: 4, z: 5 }, level)]);

  for (const level of [504, 600]) {
    it(`a one-cell pool brimming at ${level} mm draws at its cell's top`, () => {
      const f = brim(level);
      expect(tops(f, 0.5)).toEqual(new Set(["5,5"]));
      const meshes = [...waterRegions(f.ground).values()];
      expect(meshes).toHaveLength(1);
      expect(area(meshes[0]!)).toBeCloseTo(0.25, 9);
      const rig = createWater();
      rig.apply(f.ground);
      expect(drawn(rig, "wb_p")).toEqual(exposed(f, "wb_p"));
      rig.dispose();
    });
  }

  it("a capped column stays at its layer top while the level moves, and the rest move in place", () => {
    // wb_m holds (5..6, 4, 5) and (5, 5, 5): column (5, 5) tops out in layer 5, which holds the
    // level, and column (6, 5) in layer 4, capped at its top, 500 mm.
    const mixed = (level: number) => fixture((set) => {
      floor(set);
      for (let x = 4; x <= 7; x++) for (let z = 4; z <= 6; z++) set(x, 4, z, "stone");
      set(5, 4, 5, "water");
      set(6, 4, 5, "water");
      set(5, 5, 5, "water");
    }, [body("wb_m", { x: 5, y: 4, z: 5 }, level)]);
    const before = mixed(700);
    const rig = createWater();
    rig.apply(before.ground);
    expect(drawn(rig, "wb_m")).toEqual(new Map([["5,5", 0.7], ["6,5", 0.5]]));
    expect(drawn(rig, "wb_m")).toEqual(exposed(before, "wb_m"));
    const after = mixed(800);
    const { pub, ground } = editBetween(before, after);
    rig.apply(ground, pub);
    expect(rig.stats.regionsBuilt).toBe(0);
    expect(drawn(rig, "wb_m")).toEqual(new Map([["5,5", 0.8], ["6,5", 0.5]]));
    expect(snapshot(rig)).toEqual(fresh(ground));
    rig.dispose();
  });

  it("a brimming pool moved within its level's layer stays at its cell's top", () => {
    const before = brim(504);
    const rig = createWater();
    rig.apply(before.ground);
    const { pub, ground } = editBetween(before, brim(600));
    rig.apply(ground, pub);
    expect(drawn(rig, "wb_p")).toEqual(new Map([["5,5", 0.5]]));
    expect(snapshot(rig)).toEqual(fresh(ground));
    rig.dispose();
  });

  it("a lake whose level crosses into a layer it has barely spread into keeps its area", () => {
    // The breach's refill in small: wb_lake fills 8 x 8 cells of layer 4 and rises past 500 mm,
    // into layer 5, where it has spread into one cell so far. Every other column is capped at
    // 500 mm; none disappears.
    const lake = (level: number, spread: boolean) => fixture((set) => {
      floor(set);
      for (let x = 3; x <= 12; x++) for (let z = 3; z <= 12; z++) set(x, 4, z, x === 3 || x === 12 || z === 3 || z === 12 ? "stone" : "water");
      if (spread) set(5, 5, 5, "water");
    }, [body("wb_lake", { x: 4, y: 4, z: 4 }, level)]);
    const before = lake(480, false);
    const rig = createWater();
    rig.apply(before.ground);
    expect(drawn(rig, "wb_lake").size).toBe(64);
    const after = lake(520, true);
    const { pub, ground } = editBetween(before, after);
    rig.apply(ground, pub);
    const now = drawn(rig, "wb_lake");
    expect(now.size).toBe(64);
    expect(now).toEqual(exposed(after, "wb_lake"));
    expect(now.get("5,5")).toBe(0.52);
    expect(now.get("6,6")).toBe(0.5);
    expect(snapshot(rig)).toEqual(fresh(ground));
    rig.dispose();
  });
});

describe("relabelled chunks rebuild (T10 M8)", () => {
  it("a cut-off part that a written cell joins to another body leaves the old body's mesh", () => {
    // 32 x 16 x 128 blocks: two render regions along z. wb_a holds x 4..9 of row z 4 in layer 4 and
    // an arm along x 8 from z 4 to z 70, into region 1. A cobble at x 7 cuts it; water at x 10..11
    // joins the cut-off part, the arm included, to wb_b (x 12..13). Both keep their level, so
    // neither body's surface changes (sameSurface), and every written cell lies in region 0.
    const size = { x: 32, y: 16, z: 128 };
    const level = 300;
    const row = (after: boolean) => fixture((set) => {
      floor(set, size);
      for (let x = 4; x <= 13; x++) {
        if (x === 7 && after) set(x, 4, 4, "cobble");
        else if (x < 10 || x > 11 || after) set(x, 4, 4, "water");
      }
      for (let z = 5; z <= 70; z++) set(8, 4, z, "water");
    }, [body("wb_a", { x: 4, y: 4, z: 4 }, level), body("wb_b", { x: 12, y: 4, z: 4 }, level)], size);
    const before = row(false);
    const rig = createWater();
    rig.apply(before.ground);
    const names = () => rig.group.children.map((o) => o.name).filter((n) => n.startsWith("water_region_")).sort();
    expect(names()).toEqual(["water_region_0_wb_a", "water_region_0_wb_b", "water_region_1_wb_a"]);
    const { pub, ground } = editBetween(before, row(true));
    expect(ground.stats.incremental).toBe(true);
    expect(pub.changedBodies.every((id) => sameSurface(before.store.waterBody(id)!, ground.store.waterBody(id)!))).toBe(true);
    rig.apply(ground, pub);
    expect(names()).toEqual(["water_region_0_wb_a", "water_region_0_wb_b", "water_region_1_wb_b"]);
    const other = createWater();
    other.apply(ground);
    expect(names()).toEqual(other.group.children.map((o) => o.name).filter((n) => n.startsWith("water_region_")).sort());
    other.dispose();
    rig.dispose();
  });

  // The test above's geometry, with wb_b's level a parameter: wb_a holds x 4..9 of row z 4 in layer
  // 4 and the arm along x 8 into region 1; after the edit a cobble at x 7 cuts it and water at
  // x 10..11 joins the cut-off part, the arm included, to wb_b.
  const arm = (after: boolean, bLevel = 300) => fixture((set) => {
    const size = { x: 32, y: 16, z: 128 };
    floor(set, size);
    for (let x = 4; x <= 13; x++) {
      if (x === 7 && after) set(x, 4, 4, "cobble");
      else if (x < 10 || x > 11 || after) set(x, 4, 4, "water");
    }
    for (let z = 5; z <= 70; z++) set(8, 4, z, "water");
  }, [body("wb_a", { x: 4, y: 4, z: 4 }, 300), body("wb_b", { x: 12, y: 4, z: 4 }, bLevel)], { x: 32, y: 16, z: 128 });
  /** wb_b's level moved to `bLevel` within its layer, after `pub`: its meshes move in place. */
  const shiftB = (pub: BlockPublication, ground: Fixture["ground"], bLevel: number) => {
    const seq = pub.store.eventCursor + 1;
    const applied = pub.store.applyChange(changeBetween(arm(true), arm(true, bLevel), { seq }), seq);
    const next: BlockPublication = { kind: "edit", previous: pub.store, ...applied };
    return { pub: next, ground: ground.update(next) };
  };

  it("a cut-off part that a relabel moves to another body leaves the old body's mesh (final residual)", () => {
    // The edit without its cells: the Ground relabels the bodies of the changed chunks (#relabel),
    // which writes the arm's labels in region 1, where no cell changed.
    const before = arm(false);
    const rig = createWater();
    rig.apply(before.ground);
    const edit = editBetween(before, arm(true)).pub;
    const pub: BlockPublication = { ...edit, changedCells: undefined, cellBodies: undefined };
    const ground = before.ground.update(pub);
    expect(ground.stats.incremental).toBe(true);
    rig.apply(ground, pub);
    expect(snapshot(rig)).toEqual(fresh(ground));
    const later = shiftB(pub, ground, 400);
    rig.apply(later.ground, later.pub);
    expect(rig.stats.moved).toBeGreaterThan(0);
    expect(snapshot(rig)).toEqual(fresh(later.ground));
    rig.dispose();
  });

  it("a cut-off part labelled by the full-build fallback leaves the old body's mesh (final residual)", () => {
    // The edit's cells name no body for x 10..11, which become water: #follow gives up (I19) and
    // the Ground is built from the store, not incrementally.
    const before = arm(false);
    const rig = createWater();
    rig.apply(before.ground);
    const edit = editBetween(before, arm(true)).pub;
    const pub: BlockPublication = { ...edit, cellBodies: edit.cellBodies!.filter((c) => c.pos.x !== 10 && c.pos.x !== 11) };
    const ground = before.ground.update(pub);
    expect(ground.stats.incremental).toBe(false);
    rig.apply(ground, pub);
    expect(snapshot(rig)).toEqual(fresh(ground));
    const later = shiftB(pub, ground, 400);
    rig.apply(later.ground, later.pub);
    expect(rig.stats.moved).toBeGreaterThan(0);
    expect(snapshot(rig)).toEqual(fresh(later.ground));
    rig.dispose();
  });
});

describe("lighting", () => {
  it("takes the light of the moment", () => {
    const rig = createWater();
    const l = lightingFor(0.735, 1);
    rig.update(l);
    expect((rig.material.uniforms.uLight!.value as Color).toArray()).toEqual(l.waterLight);
    // At dusk it mirrors the horizon's warmth.
    expect(l.waterLight[0]).toBeGreaterThan(1.5 * l.waterLight[2]);
    rig.dispose();
  });
});

it("lets a lighthouse beam cross a pond but stops it at the edge of a bridge over that same water", () => {
  const water = [body("p1", { x: 4, y: 3, z: 4 }, -300)];
  const pond = (covered: boolean) => fixture((set) => {
    floor(set);
    carve(set, 3, [[4, 4], [5, 4]]);
    if (covered) set(5, 6, 4, "plank");
  }, water);
  const rig = createWater();
  const exposure = () => Array.from((rig.group.children[0] as Mesh).geometry.getAttribute("exposure").array);
  const a = pond(true);
  rig.apply(a.ground);
  expect(exposure()).toEqual([1, 1, 1, 1, 0, 0, 0, 0]);
  expect(rig.material.fragmentShader).toContain("uBeaconLight.r > 0.0 && vExposure > 0.5");
  const b = pond(false);
  const { ground, pub } = editBetween(a, b);
  rig.apply(ground, pub);
  expect(exposure()).toEqual([1, 1, 1, 1]);
  rig.dispose();
});
