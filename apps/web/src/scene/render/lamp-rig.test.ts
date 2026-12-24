import { readFileSync } from "node:fs";
import { type Construction } from "@symbios/contracts";
import { Color, DoubleSide, FrontSide, Group, type Mesh, MeshDepthMaterial, Object3D, OrthographicCamera, PerspectiveCamera, type PointLight, Raycaster, ShaderLib, Vector3, type WebGLProgramParametersWithUniforms, type WebGLRenderer } from "three";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { cottage } from "../../../../../assets/source/terrain/templates/cottage.ts";
import type { Ground } from "../blocks/ground.ts";
import { compileLooks } from "../blocks/mesher.ts";
import { COTTAGE_AT, cottageFixture, fixture, floor } from "../blocks/test-fixture.ts";
import { AssetLibrary } from "./assets.ts";
import { type Leaf, leafAt, WIDE } from "./door.ts";
import { besideRoom, hung, LAMP_LAYER, LampRig, OPEN_LAMPS, roofed, SHADED_LAMPS, shadesLamps } from "./lamp-rig.ts";
import { authoredLamp, type Lamp, type LightHint } from "./lamplight.ts";
import { voxelMaterial } from "./materials.ts";
import { objectStance } from "./perch.ts";
import { BlockTerrain, SHADOW_LAYER } from "./terrain-lod.ts";

const { ground, store } = cottageFixture();
const volume = store.volume;
/** A place in the cottage template's own blocks. */
const inHouse = (x: number, y: number, z: number) =>
  new Vector3(volume.origin.x + (COTTAGE_AT.x + x) / 2, volume.origin.y + (COTTAGE_AT.y + y) / 2, volume.origin.z + (COTTAGE_AT.z + z) / 2);

const lampAt = (at: Vector3, hint: Partial<LightHint> = {}, strength = 1): Lamp => {
  const anchor = new Object3D();
  anchor.position.copy(at);
  return Object.assign(authoredLamp(anchor, { color: "#ffae52", intensity: 6, distance: 11, ...hint }), { strength });
};
const focus = [0, 0, 0] as const;
const lights = (rig: LampRig) => rig.group.children as PointLight[];
const burning = (rig: LampRig) => lights(rig).filter((l) => l.intensity > 0);
/** Runs the rig until its lights have come on, and returns the time it stopped at. */
const settle = (rig: LampRig, lamps: Lamp[], from = 0, at: readonly [number, number, number] = focus): number => {
  for (let i = 0; i < 60; i++) rig.update({ lamps, focus: at, ground, creatures: [] }, from + i * 16, 0.016), drawn(rig);
  return from + 960;
};
/** What the renderer does with a shadow it has drawn. */
const drawn = (rig: LampRig) => { for (const l of lights(rig)) if (l.castShadow) l.shadow.needsUpdate = false; };

describe("lamplight in the cottage", () => {
  const house = new Group();
  const lantern = cottage().objects.find((o) => o.itemType === "furniture.lantern")!;
  const lamp = hung(ground, inHouse(lantern.x + 0.5, lantern.y + 0.5, lantern.z + 0.5), 11);
  const door = { leaf: undefined as Object3D | undefined, rest: new Vector3() };
  let terrain: BlockTerrain;

  beforeAll(async () => {
    vi.stubGlobal("ProgressEvent", Event); // GLTFLoader reports fetch progress through this browser event.
    vi.stubGlobal("fetch", (input: string | URL | Request) => {
      const path = (typeof input === "string" ? input : input instanceof URL ? input.href : input.url).replace(/^.*runtime\//, "");
      return Promise.resolve(new Response(readFileSync(new URL(`../../../../../assets/runtime/${path}`, import.meta.url))));
    });
    terrain = new BlockTerrain(compileLooks(islandManifest.blocks.materials as Parameters<typeof compileLooks>[0]), voxelMaterial({ fx: false }));
    terrain.publish({ kind: "baseline", store, previous: undefined, changedChunks: [], changedBodies: [], changedScenery: [], changedPlants: [] } as unknown as Parameters<BlockTerrain["publish"]>[0]);
    terrain.process(Infinity);
    house.add(terrain.group);
    const lib = new AssetLibrary("http://assets/runtime/");
    await lib.loadManifest();
    for (const o of cottage().objects) {
      const t = await lib.get(o.itemType);
      expect(t.placeholder, `${o.itemType}: ${lib.warnings.join()}`).toBe(false);
      const c = { anchor: { x: COTTAGE_AT.x + o.x, y: COTTAGE_AT.y + o.y, z: COTTAGE_AT.z + o.z }, footprint: t.def!.footprint, rotation: o.rotation } as unknown as Construction;
      const at = objectStance(c, volume), root = new Group();
      root.position.set(at.x, at.y, at.z);
      root.rotation.y = at.yaw;
      const model = AssetLibrary.instantiate(t);
      shadesLamps(model);
      root.add(model);
      house.add(root);
      if (o.itemType === "furniture.door") {
        door.leaf = model.getObjectByName("leaf")!;
        door.rest.copy(door.leaf.position);
      }
    }
    house.updateMatrixWorld(true);
  });
  afterAll(() => {
    terrain.dispose();
    vi.unstubAllGlobals();
  });

  /** Whether the lamp's shadow leaves a place lit: nothing its six views draw stands between. */
  const lit = (at: Vector3): boolean => {
    const way = at.clone().sub(lamp), ray = new Raycaster(lamp, way.clone().normalize(), 0.35, way.length() - 0.05);
    ray.layers.set(SHADOW_LAYER);
    ray.layers.enable(LAMP_LAYER);
    return ray.intersectObject(house, true).every((hit) => !hit.object.castShadow);
  };
  /** Whether a solid block stands between the lamp and a place. */
  const walled = (at: Vector3): boolean => {
    const way = at.clone().sub(lamp), p = new Vector3();
    const steps = Math.ceil(way.length() / 0.02);
    for (let i = 0; i < steps; i++) {
      p.copy(lamp).addScaledVector(way, i / steps);
      if (ground.solidAt({ x: Math.floor((p.x - volume.origin.x) * 2), y: Math.floor((p.y - volume.origin.y) * 2), z: Math.floor((p.z - volume.origin.z) * 2) })) return true;
    }
    return false;
  };
  /** Places a hand above the ground outside, on every side of the house. */
  const outside = (): { at: Vector3; x: number; z: number }[] => {
    const all: { at: Vector3; x: number; z: number }[] = [];
    // Off the block grid: a ray along the seam of two blocks can slip between their triangles.
    for (let x = -8.97; x < 17; x += 0.253) for (let z = -8.93; z < 19; z += 0.253) {
      if (x > -0.2 && x < 8.2 && z > -0.2 && z < 10.2) continue;
      all.push({ at: inHouse(x, 0.1, z), x, z });
    }
    return all;
  };
  const swing = (turn: number) => {
    const leaf: Leaf = { hinge: { x: door.rest.x, z: door.rest.z }, min: { x: 0, y: 0, z: -0.19 }, max: { x: 0.75, y: 2.5, z: 0.19 } };
    const at = leafAt(leaf, 0.25, turn);
    door.leaf!.position.set(at.x, door.rest.y, at.z);
    door.leaf!.rotation.y = at.yaw;
    house.updateMatrixWorld(true);
  };

  it("never comes through a wall, and falls on the grass through each window", () => {
    swing(0);
    const seen = { west: 0, south: 0, east: 0, door: 0 };
    for (const { at, x, z } of outside()) {
      if (!lit(at)) continue;
      expect(walled(at), `lit through a wall at ${x.toFixed(1)}, ${z.toFixed(1)}`).toBe(false);
      if (x < 0) seen.west++;
      else if (x > 8) seen.east++;
      else if (z > 10) seen.south++;
      else seen.door++;
    }
    expect(seen.west).toBeGreaterThan(40);
    expect(seen.south).toBeGreaterThan(40);
    expect(seen.east).toBeGreaterThan(40);
    // The shut door keeps its own light in.
    expect(seen.door).toBeLessThan(5);
  });

  it("falls out of the open door", () => {
    const front = outside().filter(({ x, z }) => z < 0 && x > 1 && x < 7).map(({ at }) => at);
    swing(0);
    const shut = front.filter(lit).length;
    swing(WIDE);
    const open = front.filter(lit);
    expect(open.length).toBeGreaterThan(shut + 60);
    for (const at of open) expect(walled(at)).toBe(false);
    swing(0);
  });

  it("is stopped by the near faces of the blocks too, which the sun's shadow leaves out", () => {
    // The ground is hollow. Drawn from far faces alone, light slips out under the outer wall's foot.
    const casters = terrain.group.children.filter((m) => m.castShadow) as Mesh[];
    expect(casters.length).toBeGreaterThan(0);
    for (const m of casters) for (const [camera, side] of [[new PerspectiveCamera(), DoubleSide], [new OrthographicCamera(), FrontSide]] as const) {
      const depth = new MeshDepthMaterial({ side: FrontSide });
      m.onBeforeShadow(undefined as never, m as never, undefined as never, camera, m.geometry, depth, undefined as never);
      expect(depth.side).toBe(side);
    }
  });

  it("needs panes that cast no shadow", () => {
    const panes: Mesh[] = [];
    house.traverse((o) => { if ((o as Mesh).isMesh && o.parent?.name === "glass") panes.push(o as Mesh); });
    expect(panes).toHaveLength(3);
    const east = outside().filter(({ x }) => x > 8.5).map(({ at }) => at);
    const through = east.filter(lit).length;
    for (const p of panes) Object.assign(p, { castShadow: true }).layers.enable(LAMP_LAYER);
    expect(east.filter(lit).length).toBe(0);
    for (const p of panes) Object.assign(p, { castShadow: false }).layers.disable(LAMP_LAYER);
    expect(east.filter(lit).length).toBe(through);
  });
});

describe("where a lamp's light hangs", () => {
  it("is over a lantern on the floor, half way between the walls", () => {
    const from = inHouse(1.5, 1.5, 8.5);
    expect(roofed(ground, from)).toBe(true);
    const at = hung(ground, from, 11);
    // The room is x 1 to 6 and z 1 to 8, in blocks.
    expect(at.x).toBeCloseTo(inHouse(4, 0, 0).x, 6);
    expect(at.z).toBeCloseTo(inHouse(0, 0, 5).z, 6);
    expect(at.y - from.y).toBeCloseTo(2.5, 6);
  });

  it("stays by a small light, and never inside a block", () => {
    const from = inHouse(1.5, 1.5, 8.5);
    expect(hung(ground, from, 1.5).toArray()).toEqual(from.toArray());
    for (let x = 1; x <= 6; x++) for (let z = 1; z <= 8; z++) for (const reach of [3, 6, 11]) {
      const p = hung(ground, inHouse(x + 0.5, 1.5, z + 0.5), reach);
      expect(ground.solidAt({ x: Math.floor((p.x - volume.origin.x) * 2), y: Math.floor((p.y - volume.origin.y) * 2), z: Math.floor((p.z - volume.origin.z) * 2) })).toBe(false);
    }
  });

  it("never leaves the building, round a corner or through an open window", () => {
    const ROOF = 10;
    /** A building of these rooms (x0, x1, z0, z1 in blocks, inclusive), walled and roofed, with gaps in its walls. */
    const building = (rooms: number[][], gaps: number[][] = []) => fixture((set) => {
      floor(set);
      const inside = (x: number, z: number) => rooms.some(([x0, x1, z0, z1]) => x >= x0! && x <= x1! && z >= z0! && z <= z1!);
      const near = (x: number, z: number) => [-1, 0, 1].some((i) => [-1, 0, 1].some((j) => inside(x + i, z + j)));
      for (let x = 0; x < 32; x++) for (let z = 0; z < 32; z++) {
        if (!near(x, z)) continue;
        set(x, ROOF, z, "plank");
        if (!inside(x, z)) for (let y = 4; y < ROOF; y++) if (!gaps.some(([gx, gz, low]) => gx === x && gz === z && y >= low!)) set(x, y, z, "plank");
      }
    }, []).ground;
    const at = (x: number, y: number, z: number) => new Vector3(-4 + (x + 0.5) / 2, -2 + (y + 0.5) / 2, -4 + (z + 0.5) / 2);
    const cases: [string, Ground, Vector3[]][] = [
      ["an L", building([[5, 14, 5, 6], [5, 6, 5, 14]]), [at(5, 4, 5), at(6, 4, 6), at(14, 4, 5), at(5, 4, 14)]],
      ["a small room with a window up to the roof", building([[8, 11, 8, 12]], [[12, 10, 6], [12, 11, 6]]), [at(8, 4, 10), at(11, 4, 10), at(8, 4, 8)]],
      ["a room with a doorway", building([[8, 13, 8, 13]], [[10, 7, 4], [11, 7, 4]]), [at(10, 4, 13), at(11, 4, 8), at(8, 4, 8)]],
    ];
    for (const [name, g, places] of cases) for (const from of places) for (const reach of [6, 11, 20]) {
      const p = hung(g, from, reach);
      const solid = g.solidAt({ x: Math.floor((p.x + 4) * 2), y: Math.floor((p.y + 2) * 2), z: Math.floor((p.z + 4) * 2) });
      expect([roofed(g, p), solid], `${name}: ${from.toArray()} to ${p.toArray()}`).toEqual([true, false]);
    }
  });

  it("falls out before a stove's door, under a roof too, and stays at the door when a wall is there", () => {
    const at = inHouse(3.5, 2.5, 3.5), stove = lampAt(at, { before: 0.42 });
    const place = (yaw: number) => {
      const rig = new LampRig(64);
      stove.anchor.rotation.y = yaw;
      stove.anchor.updateMatrixWorld(true);
      settle(rig, [stove], 0, at.toArray() as [number, number, number]);
      return burning(rig)[0]!.position.clone().sub(at);
    };
    expect(roofed(ground, at)).toBe(true);
    for (const yaw of [0, Math.PI / 2]) {
      const out = place(yaw);
      expect([out.x, out.y, out.z].map((v) => +v.toFixed(6))).toEqual([Math.sin(yaw), 0, Math.cos(yaw)].map((v) => +(v * 0.42).toFixed(6)));
    }
    // One block before a wall there is no room for it.
    at.copy(inHouse(1.2, 2.5, 3.5));
    stove.anchor.position.copy(at);
    expect(place(-Math.PI / 2).length()).toBe(0);
  });

  it("is the lamp's own place in the open", () => {
    const from = inHouse(-4, 1.5, 4);
    expect(roofed(ground, from)).toBe(false);
    const rig = new LampRig(64);
    settle(rig, [lampAt(from, { distance: 1 })]);
    expect(burning(rig)).toHaveLength(1);
    expect(burning(rig)[0]!.castShadow).toBe(false);
    expect(burning(rig)[0]!.position.toArray()).toEqual(from.toArray());
  });
});

describe("the lamp budget", () => {
  const indoors = Array.from({ length: 5 }, (_, i) => lampAt(inHouse(1.5 + i, 1.5, 2.5)));
  // Too weak to reach the house.
  const outdoors = Array.from({ length: 9 }, (_, i) => lampAt(inHouse(-3 - i, 1.5, 4), { distance: 1 }));

  it("lights the nearest few, and a roofed lamp only with a shadow", () => {
    const rig = new LampRig(64);
    settle(rig, [...outdoors, ...indoors], 0, inHouse(0, 1, 3).toArray());
    const on = burning(rig);
    expect(on.filter((l) => l.castShadow)).toHaveLength(SHADED_LAMPS);
    expect(on.filter((l) => !l.castShadow)).toHaveLength(OPEN_LAMPS);
    const open = on.filter((l) => !l.castShadow).map((l) => l.position.x).sort((a, b) => b - a);
    expect(open).toEqual(outdoors.slice(0, OPEN_LAMPS).map((l) => l.anchor.position.x));
    for (const l of on) if (!l.castShadow) expect(roofed(ground, l.position)).toBe(false);
  });

  it("gives a lamp beside the house a shadow, unless two inside need them", () => {
    const beside = lampAt(inHouse(-1.5, 1.5, 4)), far = lampAt(inHouse(-7, 1.5, -7), { distance: 2 });
    expect(besideRoom(ground, beside.anchor.position, 11)).toBe(true);
    expect(besideRoom(ground, far.anchor.position, 2)).toBe(false);
    const rig = new LampRig(64);
    const shadedAt = () => burning(rig).filter((l) => l.castShadow).map((l) => l.position.toArray().toString());
    const spot = beside.anchor.position.toArray().toString();
    let now = settle(rig, [beside, far, indoors[0]!]);
    expect(shadedAt()).toContain(spot);
    expect(burning(rig)).toHaveLength(3);
    now = settle(rig, [beside, far, indoors[0]!, indoors[4]!], now);
    now = settle(rig, [beside, far, indoors[0]!, indoors[4]!], now);
    expect(shadedAt()).toHaveLength(2);
    expect(shadedAt()).not.toContain(spot);
    // It still burns, without one.
    expect(burning(rig).map((l) => l.position.toArray().toString())).toContain(spot);
  });

  it("draws no light for a lamp that is hidden", () => {
    const lamp = lampAt(inHouse(-4, 1.5, 4), { distance: 1 }), model = new Group();
    model.add(lamp.anchor);
    const rig = new LampRig(64);
    let now = settle(rig, [lamp]);
    expect(burning(rig)).toHaveLength(1);
    model.visible = false;
    now = settle(rig, [lamp], now);
    expect(burning(rig)).toHaveLength(0);
  });

  it("never changes what a shader is compiled for", () => {
    const rig = new LampRig(64);
    const compiledFor = () => lights(rig).map((l) => [l.visible, l.castShadow]).toString();
    const before = compiledFor();
    let now = 0;
    for (const lamps of [[], [indoors[0]!], [...indoors, ...outdoors], [{ ...outdoors[0]!, strength: 0 }], []]) {
      now = settle(rig, lamps, now);
      expect(compiledFor()).toBe(before);
    }
    expect(burning(rig)).toHaveLength(0);
    expect(lights(rig)).toHaveLength(SHADED_LAMPS + OPEN_LAMPS);
  });

  it("hands a light over only for a lamp clearly nearer, by going out and coming on", () => {
    const rig = new LampRig(64);
    const five = outdoors.slice(0, OPEN_LAMPS + 1);
    let now = settle(rig, five, 0, inHouse(-3, 1.5, 4).toArray());
    const held = () => burning(rig).map((l) => l.position.x).sort((a, b) => a - b);
    const first = held();
    // A little toward the fifth: nothing changes. All the way: it takes the first's place.
    now = settle(rig, five, now, inHouse(-5.1, 1.5, 4).toArray());
    expect(held()).toEqual(first);
    let last = new Map(lights(rig).map((l) => [l, l.intensity]));
    for (let i = 0; i < 120; i++) {
      rig.update({ lamps: five, focus: inHouse(-9, 1.5, 4).toArray(), ground, creatures: [] }, (now += 16), 0.016);
      for (const l of lights(rig)) expect(Math.abs(l.intensity - last.get(l)!)).toBeLessThan(0.5);
      last = new Map(lights(rig).map((l) => [l, l.intensity]));
    }
    expect(held()).not.toEqual(first);
    expect(held()).toContain(five[OPEN_LAMPS]!.anchor.position.x);
  });
});

describe("a lamp's shadow", () => {
  const lamp = lampAt(inHouse(1.5, 1.5, 8.5));
  const creature = (x: number, z: number) => Object.assign(new Group(), { name: "creature" }).translateX(inHouse(x, 0, 0).x).translateY(inHouse(0, 1, 0).y).translateZ(inHouse(0, 0, z).z);
  const draws = (rig: LampRig, creatures: () => Object3D[], from: number, seconds: number, step = 1000 / 120): number => {
    let n = 0;
    for (let t = 0; t < seconds * 1000; t += step) {
      if (rig.update({ lamps: [lamp], focus, ground, creatures: creatures() }, from + t, step / 1000)) n++;
      drawn(rig);
    }
    return n;
  };

  it("is not drawn again in a still room", () => {
    const rig = new LampRig(64);
    expect(rig.update({ lamps: [], focus, ground, creatures: [] }, 0, 0.016), "each map is drawn once").toBe(true);
    const now = settle(rig, [lamp]);
    expect(draws(rig, () => [], now, 3)).toBe(0);
    // A creature far out of its reach changes nothing.
    let x = 40;
    expect(draws(rig, () => [creature((x += 0.1), 40)], now + 3000, 3)).toBe(0);
    rig.invalidate();
    expect(draws(rig, () => [], now + 6000, 1)).toBe(1);
  });

  it("is not drawn for a light no lamp has, however much changes", () => {
    const rig = new LampRig(64);
    rig.update({ lamps: [], focus, ground, creatures: [] }, 0, 0.016);
    drawn(rig);
    for (let i = 1; i < 50; i++) {
      rig.invalidate();
      expect(rig.update({ lamps: [], focus, ground, creatures: [] }, i * 16, 0.016)).toBe(false);
    }
  });

  it("follows a door that swings thirty times a second at most, to where it stops", () => {
    const rig = new LampRig(64);
    const now = settle(rig, [lamp]);
    let n = 0, last = 0;
    for (let i = 0; i < 120; i++) {
      const t = now + (i * 1000) / 120;
      if (i < 60) rig.invalidate(); // half a second of swinging
      if (rig.update({ lamps: [lamp], focus, ground, creatures: [] }, t, 1 / 120)) n++, (last = i);
      // Only the light in use: the other shadow stays as it is.
      expect(lights(rig).filter((l) => l.castShadow && l.shadow.needsUpdate).length).toBeLessThanOrEqual(1);
      drawn(rig);
    }
    expect(n).toBeGreaterThan(12);
    expect(n).toBeLessThanOrEqual(17);
    expect(last).toBeGreaterThanOrEqual(59);
  });

  it("follows a creature in reach, thirty times a second at most, and lets it go", () => {
    const rig = new LampRig(64);
    let now = settle(rig, [lamp]);
    let z = 2;
    const walking = draws(rig, () => [creature(3, (z += 0.01))], now, 2);
    expect(walking).toBeGreaterThan(50);
    expect(walking).toBeLessThanOrEqual(61);
    // Outside, far from the lamp, ten will do.
    let x = 16;
    const outside = draws(rig, () => [creature((x += 0.01), 4)], (now += 2000), 2);
    expect(outside).toBeGreaterThan(14);
    expect(outside).toBeLessThanOrEqual(21);
    // Standing it only breathes.
    const still = creature(3, 4);
    draws(rig, () => [still], (now += 2000), 0.2);
    const breathing = draws(rig, () => [still], (now += 200), 2);
    expect(breathing).toBeGreaterThan(10);
    expect(breathing).toBeLessThanOrEqual(17);
    // Gone, its shadow goes with it, once.
    expect(draws(rig, () => [], (now += 2000), 2)).toBe(1);
  });
});

describe("the voxel shader", () => {
  it("lights with lamps in a voxel's own colour, and skips the ones out of reach", () => {
    const shader = { uniforms: {}, vertexShader: ShaderLib.standard.vertexShader, fragmentShader: ShaderLib.standard.fragmentShader } as WebGLProgramParametersWithUniforms;
    voxelMaterial({ fx: true }).onBeforeCompile(shader, undefined as unknown as WebGLRenderer);
    const src = shader.fragmentShader;
    const order = ["vec3 lampAlbedo = diffuseColor.rgb;", "float lum =", "if ( pointLights[ i ].color.r > 0.0 ) {", "lampShadow( pointShadowMap[ i ]", "BRDF_Lambert( lampAlbedo )", "getDirectionalLightInfo( directionalLight, directLight );"];
    const at = order.map((s) => src.indexOf(s));
    expect(at.every((i) => i >= 0), JSON.stringify(at)).toBe(true);
    expect([...at].sort((a, b) => a - b)).toEqual(at);
    expect(new Color("#ffae52").r).toBeGreaterThan(new Color("#ffae52").b);
  });
});
