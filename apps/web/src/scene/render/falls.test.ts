import { Color, SRGBColorSpace, type InstancedMesh, type MeshLambertMaterial, type Object3D } from "three";
import { describe, expect, it } from "vitest";
import type { BlockPublication } from "../blocks/sync.ts";
import { body, editBetween, fixture, floor, TEST_SLURRY, type Setter } from "../blocks/test-fixture.ts";
import { islandBlocks } from "../fixtures/island-export.ts";
import { lightingFor } from "./daylight.ts";
import { createFalls, fallEmitters, fallSeed, type FallEmitter, type FallsRig } from "./falls.ts";
import { FALL_DEFAULTS } from "./liquid-looks.ts";
import { SHADOW_LAYER } from "./terrain-lod.ts";
import { createWater } from "./water.ts";

const light = lightingFor(0.5, 1);

/** The rig's one instanced mesh of cubes. */
function cubes(rig: FallsRig): InstancedMesh {
  const found: InstancedMesh[] = [];
  rig.group.traverse((o: Object3D) => {
    if ((o as InstancedMesh).isInstancedMesh) found.push(o as InstancedMesh);
  });
  expect(found).toHaveLength(1);
  return found[0]!;
}

/** The drawn instance matrices, 16 floats per cube. */
const matrices = (rig: FallsRig): number[] => {
  const m = cubes(rig);
  return Array.from((m.instanceMatrix.array as Float32Array).subarray(0, m.count * 16));
};

/** Cube centres, world metres, in instance order. */
const centres = (rig: FallsRig): [number, number, number][] => {
  const m = matrices(rig);
  const out: [number, number, number][] = [];
  for (let o = 0; o < m.length; o += 16) out.push([m[o + 12]!, m[o + 13]!, m[o + 14]!]);
  return out;
};

const keyOf = (at: { x: number; y: number; z: number }, to: string): string => `${at.x},${at.y},${at.z},${to}`;

// Default fixture: origin (-4, -2, -4) m, 0.5 m blocks; layer 5 spans 0.5 to 1 m. The spring’s
// four cells at (4,5,4..7) stand on stone; its fall at (4,5,4) pours over the air at (5,5,4) into the
// one-cell pool `low` at (5,3,4), level -0.3 m.
const pools = (levelMm: number, liquid = "water") =>
  fixture((set: Setter) => {
    floor(set);
    for (let z = 4; z < 8; z++) {
      set(4, 4, z, "stone");
      set(4, 5, z, liquid);
    }
    set(5, 3, 4, liquid);
  }, [body("low", { x: 5, y: 3, z: 4 }, -300), body("up", { x: 4, y: 5, z: 4 }, levelMm, "spring", [{ at: { x: 4, y: 5, z: 4 }, to: "low" }])], undefined, undefined, liquid === "water" ? [] : [TEST_SLURRY]);

describe("fall emitters (plan 5, V3)", () => {
  it("waits for a refilling spring-fed pool to reach its spill head before drawing the next fall", () => {
    const cascade = (level: number) => fixture((set) => {
      floor(set);
      set(3, 6, 4, "stone");
      set(3, 7, 4, "water");
      for (let z = 4; z < 8; z++) {
        set(4, 4, z, "stone");
        set(4, 5, z, "water");
      }
      set(5, 3, 4, "water");
    }, [
      body("low", { x: 5, y: 3, z: 4 }, -300),
      body("pool", { x: 4, y: 5, z: 4 }, level, "pool", [{ at: { x: 4, y: 5, z: 4 }, to: "low" }]),
      body("spring", { x: 3, y: 7, z: 4 }, 1875, "spring", [{ at: { x: 3, y: 7, z: 4 }, to: "pool" }]),
    ]);
    // The pool's lip is at 0.5 m and the island's spill head is 125 mm: 599 mm holds, 875 mm spills.
    const rig = createFalls();
    const filling = cascade(599), full = cascade(875);
    rig.apply(filling.ground, undefined);
    expect(rig.stats()).toMatchObject({ emitters: 2, cubes: 32 });
    const { ground, pub } = editBetween(filling, full);
    rig.apply(ground, pub);
    expect(rig.stats()).toMatchObject({ emitters: 2, cubes: 64 });
    rig.dispose();
  });

  it("draws a fed land sheet's falls below the spill head; a formed pool deeper than one layer waits (liquids law 10)", () => {
    // The same cascade, but the middle pool formed during the run (a wb_f ID): in one layer it is a
    // land sheet, which pours from its lip with no head. With a second layer under it, it keeps the head.
    const cascade = (id: string, level: number, deep: boolean) => fixture((set) => {
      floor(set);
      set(3, 6, 4, "stone");
      set(3, 7, 4, "water");
      for (let z = 4; z < 8; z++) {
        set(4, deep ? 3 : 4, z, "stone");
        if (deep) set(4, 4, z, "water");
        set(4, 5, z, "water");
      }
      set(5, 3, 4, "water");
    }, [
      body("low", { x: 5, y: 3, z: 4 }, -300),
      body(id, { x: 4, y: deep ? 4 : 5, z: 4 }, level, "pool", [{ at: { x: 4, y: 5, z: 4 }, to: "low" }]),
      body("spring", { x: 3, y: 7, z: 4 }, 1875, "spring", [{ at: { x: 3, y: 7, z: 4 }, to: id }]),
    ].sort((a, b) => (a.id < b.id ? -1 : 1)));
    const drawn = (id: string, deep: boolean) => {
      const rig = createFalls();
      rig.apply(cascade(id, 599, deep).ground, undefined);
      const { cubes } = rig.stats();
      rig.dispose();
      return cubes;
    };
    // The spring's fall alone draws 32 cubes; the sheet's own fall adds a few at its 99 mm head.
    expect(drawn("wb_f000007", false)).toBeGreaterThan(32);
    expect(drawn("wb_f000007", true)).toBe(32);
    expect(drawn("pool", false)).toBe(32);
  });

  it("a stranded 94 L pool keeps its outlet but stops drawing water after the last discharge", () => {
    const pocket = (level: number) => fixture((set) => {
      floor(set);
      set(4, 4, 4, "stone");
      set(4, 5, 4, "water");
      set(5, 3, 4, "water");
    }, [body("low", { x: 5, y: 3, z: 4 }, -300),
      body("up", { x: 4, y: 5, z: 4 }, level, "pool", [{ at: { x: 4, y: 5, z: 4 }, to: "low" }])]);
    const rig = createFalls();
    const full = pocket(988), rest = pocket(876);
    expect(rest.store.waterBody("up")!.volumeLiters).toBe(94);
    rig.apply(full.ground, undefined);
    rig.update(100, light);
    const { ground, pub } = editBetween(full, rest);
    rig.apply(ground, pub);
    rig.update(300, light);
    expect(cubes(rig).count).toBeGreaterThan(0);
    rig.update(3_000, light);
    expect(cubes(rig).count).toBe(0);
    expect(rig.keys()).toEqual(["4,5,4,low"]);
    rig.apply(ground, undefined);
    expect(cubes(rig).count).toBe(0);
    rig.dispose();
  });

  it("one emitter per fall lip", () => {
    const { store, ground } = islandBlocks();
    const falls = store.water.flatMap((b) => b.falls.map((f) => keyOf(f.at, f.to)));
    expect(falls).toHaveLength(132);
    const emitters = fallEmitters(ground);
    expect(emitters.map((e) => e.key)).toEqual(falls);
    // Each at its lip face: the first of +x, -x, +z, -z whose neighbour column holds the target at
    // or below the lip, as the fall sheets chose. Pinned from the export.
    const by = new Map(emitters.map((e) => [e.key, e]));
    const lake = by.get("393,27,166,wb_river_11")!;
    expect(lake.dir).toEqual([1, 0]);
    expect(lake.origin).toEqual([-128 + 394 * 0.5, 5.625, -128 + 166.5 * 0.5]); // the +x face's centre, at the lake's level
    const spring = by.get("262,31,115,wb_lake")!;
    expect(spring.dir).toEqual([0, 1]);
    expect(spring.origin).toEqual([-128 + 262.5 * 0.5, 7.625, -128 + 116 * 0.5]);
    for (const [key, dir] of [["461,17,242,wb_sea", [1, 0]], ["48,17,328,wb_sea", [-1, 0]], ["434,23,187,wb_river_07", [0, 1]], ["425,26,166,wb_river_08", [1, 0]], ["288,21,275,wb_brook_05", [0, 1]]] as const)
      expect(by.get(key)!.dir, key).toEqual(dir);
    for (const e of emitters) {
      const beyond = { x: e.at.x + e.dir[0], z: e.at.z + e.dir[1] };
      let holds = false;
      for (let y = e.at.y; y >= 0 && !holds; y--) holds = ground.waterAtCell({ x: beyond.x, y, z: beyond.z })?.id === e.to;
      expect(holds, e.key).toBe(true);
      // At rest every head is the 125 mm spill head: a third of the 375 mm reference, so
      // round(32 / 3) = 11 cubes at the 0.2 m/s floor, in water's falls look.
      const from = store.waterBody(e.from)!, to = store.waterBody(e.to)!;
      expect(from.falls.some((f) => keyOf(f.at, f.to) === e.key)).toBe(true);
      expect([e.headMm, e.cubes, e.speed, e.liquid], e.key).toEqual([125, 11, 0.2, "water"]);
      expect(e.look).toBe(FALL_DEFAULTS);
      expect(e.seed).toBe(fallSeed(e.key));
      expect(e.life, e.key).toBeCloseTo(Math.sqrt((2 * (from.levelMm - to.levelMm)) / 1000 / 9.8), 12);
    }
    // Only the spring's chain draws at rest: wb_river_16 into the lake, the lake into wb_river_11,
    // and on down wb_river_08, 07, 05, 04 and 02 to the sea, 42 lips. The rills and creeks are
    // rain-fed pools with no inflow at rest, so their 90 lips stay quiet until it rains.
    const rig = createFalls();
    rig.apply(ground, undefined);
    expect(rig.stats()).toMatchObject({ emitters: 132, cubes: 42 * 11 });
    rig.dispose();
  });

  it("seeds each fall with FNV-1a of \"x,y,z,to\"", () => {
    // The standard 32-bit test vectors.
    expect(fallSeed("")).toBe(0x811c9dc5);
    expect(fallSeed("a")).toBe(0xe40c292c);
    expect(fallSeed("foobar")).toBe(0xbf9cf968);
    expect(new Set(fallEmitters(islandBlocks().ground).map((e) => e.seed)).size).toBe(132);
  });

  it("particles are deterministic", () => {
    const { ground } = islandBlocks();
    const a = createFalls(), b = createFalls();
    a.apply(ground, undefined);
    b.apply(ground, undefined);
    a.update(12_345.6, light);
    b.update(12_345.6, light);
    const first = matrices(a);
    expect(first).toHaveLength(42 * 11 * 16);
    expect(matrices(b)).toEqual(first);
    // A pure function of the time: the same time gives the same cubes whatever was drawn before,
    // in the same buffer.
    const buffer = cubes(a).instanceMatrix.array;
    a.update(99_000, light);
    expect(matrices(a)).not.toEqual(first);
    a.update(12_345.6, light);
    expect(matrices(a)).toEqual(first);
    expect(cubes(a).instanceMatrix.array).toBe(buffer);
    a.dispose();
    b.dispose();
  });

  it("cubes leave the lip face and fall to the target's level within one block's width", () => {
    const f = pools(875);
    const [e] = fallEmitters(f.ground) as [FallEmitter];
    expect(e.key).toBe("4,5,4,low");
    expect(e.dir).toEqual([1, 0]);
    expect(e.origin).toEqual([wx(5), 0.875, wx(4) + 0.25]);
    expect(e.life).toBeCloseTo(Math.sqrt((2 * 1.175) / 9.8), 12);
    const rig = createFalls();
    rig.apply(f.ground, undefined);
    const c = FALL_DEFAULTS.cube;
    const eps = 1e-5;
    let low = 0, high = 0;
    for (const nowMs of [0, 137, 1000, 4321.5, 86_400_000]) {
      rig.update(nowMs, light);
      const all = centres(rig);
      expect(all).toHaveLength(32);
      for (const [x, y, z] of all) {
        expect(x).toBeGreaterThanOrEqual(wx(5) + c / 2 - eps); // outside the face
        expect(x).toBeLessThanOrEqual(wx(5) + c / 2 + e.speed * e.life + eps);
        expect(y).toBeLessThanOrEqual(0.875 - c / 2 + eps); // from the source's level
        expect(y).toBeGreaterThanOrEqual(-0.3 - c / 2 - eps); // to the target's
        expect(Math.abs(z - e.origin[2])).toBeLessThanOrEqual((0.5 - c) / 2 + eps); // across the face
        if (y < (0.875 - 0.3) / 2) low++;
        else high++;
      }
    }
    expect(low).toBeGreaterThan(0);
    expect(high).toBeGreaterThan(0);
    rig.dispose();
  });

  it("rate scales with the head", () => {
    // 875 mm is 375 mm above the bottom of layer 5 (500 mm), the reference head; raised by 375 mm,
    // the head doubles.
    const rest = pools(875), raised = pools(1250);
    const [a] = fallEmitters(rest.ground) as [FallEmitter];
    const [b] = fallEmitters(raised.ground) as [FallEmitter];
    expect([a.headMm, a.cubes, a.speed]).toEqual([375, 32, 0.5]);
    // The cubes per lip are already at the range's cap, so only the speed doubles.
    expect([b.headMm, b.cubes, b.speed]).toEqual([750, 32, 1]);
    // Below the reference head the cubes per lip fall with it.
    const [low] = fallEmitters(pools(688).ground) as [FallEmitter];
    expect([low.headMm, low.cubes]).toEqual([188, 16]);
    expect(low.speed).toBeCloseTo(0.25, 2);
    expect(b.life).toBeGreaterThan(a.life);
    const rig = createFalls();
    rig.apply(rest.ground, undefined);
    expect(rig.stats().cubes).toBe(32);
    // A level-only publication keeps the emitter, at the new rate.
    const { pub, ground } = editBetween(rest, raised);
    expect(pub.changedBodies).toEqual(["up"]);
    rig.apply(ground, pub);
    expect(rig.stats()).toEqual({ emitters: 1, cubes: 32, opened: 0, closed: 0 });
    rig.update(500, light);
    expect(centres(rig)).toHaveLength(32);
    rig.dispose();
  });

  it("a fall laid out again is drawn in place before the next update", () => {
    // A publication may land between an update and the render: the new cubes must not sit at the
    // origin for that frame.
    const rest = pools(875), raised = pools(1250);
    const rig = createFalls();
    rig.apply(rest.ground, undefined);
    rig.update(4_321.5, light);
    const { pub, ground } = editBetween(rest, raised);
    rig.apply(ground, pub);
    const fresh = createFalls();
    fresh.apply(ground, undefined);
    fresh.update(4_321.5, light);
    expect(matrices(rig)).toEqual(matrices(fresh));
    rig.dispose();
    fresh.dispose();
  });

  it("a closed fall loses its emitter and a new one gains one", () => {
    // The lake loses its six falls over y27 and gains one a layer down at (393,26,166), where the
    // breach digs, whose +x neighbour column holds wb_river_11 at y26. Its head is 625 mm (the
    // lake's 5625 over 5000).
    const { store, ground } = islandBlocks();
    const rig = createFalls();
    rig.apply(ground, undefined);
    const lake = store.waterBody("wb_lake")!;
    expect(lake.falls).toHaveLength(6);
    const opened = { at: { x: 393, y: 26, z: 166 }, to: "wb_river_11" };
    const seq = store.eventCursor + 1;
    const applied = store.applyChange({ cells: [], wet: [], bodies: [{ ...structuredClone(lake), falls: [opened] }], removedBodies: [], chunks: [], scenery: [] }, seq);
    const pub: BlockPublication = { kind: "edit", previous: store, ...applied };
    expect(pub.changedBodies).toEqual(["wb_lake"]);
    const after = ground.update(pub);
    rig.apply(after, pub);
    // The spring's chain keeps its other 36 lips at 11 cubes; the new lip's head gives the full 32.
    expect(rig.stats()).toEqual({ emitters: 127, cubes: 36 * 11 + 32, opened: 1, closed: 6 });
    const keys = fallEmitters(after).map((e) => e.key);
    for (const f of lake.falls) expect(keys).not.toContain(keyOf(f.at, f.to));
    const fresh = fallEmitters(after).find((e) => e.key === keyOf(opened.at, opened.to))!;
    expect([fresh.dir, fresh.headMm, fresh.cubes, fresh.speed]).toEqual([[1, 0], 625, 32, 0.5 * (625 / 375)]);
    rig.update(2_000, light);
    expect(centres(rig)).toHaveLength(36 * 11 + 32);
    rig.dispose();
  });

  it("the default rig draws 11 cubes of a quarter block per fed lip at rest, laid out once", () => {
    const { ground } = islandBlocks();
    const rig = createFalls();
    rig.apply(ground, undefined);
    expect(rig.stats()).toMatchObject({ emitters: 132, cubes: 42 * 11 });
    const before = cubes(rig);
    rig.apply(ground, undefined);
    expect(rig.stats()).toEqual({ emitters: 132, cubes: 42 * 11, opened: 0, closed: 0 });
    expect(cubes(rig)).toBe(before);
    rig.update(1_000, light);
    const mat = matrices(rig);
    for (let o = 0; o < mat.length; o += 16) expect([mat[o], mat[o + 5], mat[o + 10]]).toEqual([0.125, 0.125, 0.125]);
    rig.dispose();
  });

  it("keys lists the drawn emitters' (at, to), in draw order", () => {
    const { store, ground } = islandBlocks();
    const rig = createFalls();
    expect(rig.keys()).toEqual([]);
    rig.apply(ground, undefined);
    expect(rig.keys()).toEqual(store.water.flatMap((b) => b.falls.map((f) => keyOf(f.at, f.to))));
    rig.dispose();
  });

  it("cubes cast no shadow and are not emissive", () => {
    const rig = createFalls();
    rig.apply(islandBlocks().ground, undefined);
    const m = cubes(rig);
    expect(m.castShadow).toBe(false);
    expect(m.receiveShadow).toBe(false);
    const material = m.material as MeshLambertMaterial;
    expect(["MeshBasicMaterial", "MeshLambertMaterial"]).toContain(material.type);
    if (material.type === "MeshLambertMaterial") expect(material.emissive.getHex()).toBe(0);
    // The default layer only: not the shadow pass's, and no other (the scene has no bloom layer).
    expect(m.layers.mask).toBe(1);
    expect(m.layers.isEnabled(SHADOW_LAYER)).toBe(false);
    // Unit cubes, sized per emitter by its matrix.
    expect(m.geometry.type).toBe("BoxGeometry");
    rig.update(1_000, light);
    const mat = matrices(rig);
    for (let o = 0; o < mat.length; o += 16) expect([mat[o], mat[o + 5], mat[o + 10]]).toEqual([FALL_DEFAULTS.cube, FALL_DEFAULTS.cube, FALL_DEFAULTS.cube]);
    rig.dispose();
  });

  it("falls take their look from the source body's liquid", () => {
    const rig = createFalls();
    rig.apply(islandBlocks().ground, undefined);
    const m = cubes(rig);
    const want = new Color().setRGB(FALL_DEFAULTS.color[0] / 255, FALL_DEFAULTS.color[1] / 255, FALL_DEFAULTS.color[2] / 255, SRGBColorSpace);
    const colors = m.instanceColor!.array as Float32Array;
    for (let i = 0; i < m.count; i++) {
      expect(colors[i * 3]).toBeCloseTo(want.r, 6);
      expect(colors[i * 3 + 1]).toBeCloseTo(want.g, 6);
      expect(colors[i * 3 + 2]).toBeCloseTo(want.b, 6);
    }
    rig.dispose();
    // A liquid with no look draws no fall in water's: it is refused.
    expect(() => createFalls().apply(pools(875, "test_slurry").ground, undefined)).toThrow(/no look for liquid "test_slurry"/);
  });

  it("is lit like the water surface", () => {
    const rig = createFalls();
    rig.apply(islandBlocks().ground, undefined);
    const water = createWater();
    for (const l of [lightingFor(0.5, 1), lightingFor(0.0, 0.1)]) {
      rig.update(1_000, l);
      water.update(l);
      const u = water.material.uniforms;
      const ambient = u.uAmbient!.value as Color;
      const key = u.uKeyDir!.value as { y: number };
      const intensity = Math.hypot(ambient.r, ambient.g) * (key.y * 0.5 + 0.5);
      const c = (cubes(rig).material as MeshLambertMaterial).color;
      expect([c.r, c.g, c.b].map((v) => +v.toFixed(6))).toEqual([intensity, intensity, intensity].map((v) => +v.toFixed(6)));
    }
    rig.dispose();
    water.dispose();
  });
});

const wx = (bx: number): number => -4 + bx / 2;
