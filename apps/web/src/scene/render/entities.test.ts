import { readFile } from "node:fs/promises";
import { type Activity, parse, type Entity, type QuarterTurns, type StationJob, type WorldEvent } from "@symbios/contracts";
import { EntityFixtures, WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { Box3, InstancedMesh, Layers, Matrix4, type Mesh, type Object3D, Quaternion, Raycaster, Vector3 } from "three";
import { afterEach, describe, expect, it, vi } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { body, DEFAULT_ORIGIN, DEFAULT_SIZE, fixture, floor, rulesFor } from "../blocks/test-fixture.ts";
import { islandBlocks } from "../fixtures/island-export.ts";
import { PoseInterpolator } from "../stream/interpolation.ts";
import { WorldStore } from "../stream/world-store.ts";
import { STROKES } from "../typing.ts";
import { AssetLibrary } from "./assets.ts";
import { OPENING_SECONDS } from "./cutaway.ts";
import { EntityRegistry, stationVariant } from "./entities.ts";
import { objectStance } from "./perch.ts";
import { pickVisible } from "./picking.ts";
import { SHADOW_LAYER } from "./terrain-lod.ts";
import { createWater } from "./water.ts";

const world = parse("WorldManifest", islandManifest);
const placed = EntityFixtures["ready-kiln"]!;
afterEach(() => vi.unstubAllGlobals());

// Exercise the actual GLB hierarchy and hints, including delayed responses.
async function viewer() {
  const base = "https://fixture.invalid/";
  const lib = new AssetLibrary(base);
  const pending = new Map<string, Promise<void>>();
  vi.stubGlobal("ProgressEvent", Event);
  vi.stubGlobal("fetch", async (request: Request | string) => {
    const path = (typeof request === "string" ? request : request.url).slice(base.length);
    await pending.get(path);
    return new Response(new Uint8Array(await readFile(new URL("../../../../../assets/runtime/" + path, import.meta.url))));
  });
  await lib.loadManifest();
  const delay = (id: string) => {
    const gate = Promise.withResolvers<void>();
    pending.set(lib.definition(id)!.runtime!.path.replace(/^assets\/runtime\//, ""), gate.promise);
    return gate.resolve;
  };
  const registry = new EntityRegistry(lib, world.blocks.volume);
  registry.workshop = world.workshop;
  const store = new WorldStore();
  const interp = new PoseInterpolator();
  const draw = (e: Entity, lamps = 0) => {
    store.entities.set(e.id, e);
    registry.sync(store, interp, 1 / 60, lamps);
    return registry.object(e.id)!;
  };
  return { lib, delay, registry, draw, interp, store };
}

describe("animals", () => {
  const sheep = EntityFixtures.sheep!;
  const at = (x: number, z: number, more: Partial<Entity> = {}): Entity => ({ ...sheep, ...more, transform: { position: { x, y: 0, z }, yaw: 0 } });

  it("draws what the server says an animal does, as something that moves and casts no fixed shadow", async () => {
    const { lib, registry, draw, interp, store } = await viewer();
    draw(at(0, 0));
    await lib.get("animal.sheep");
    draw(at(0, 0));
    expect(registry.animal(sheep.id)!.current).toBe("graze");
    expect(registry.creature(sheep.id)).toBeUndefined();
    expect([...registry.movers()]).toEqual([registry.object(sheep.id)]);
    const revision = registry.shadowRevision;
    draw(at(0.1, 0, { animal: { species: "animal.sheep", mode: "sleep" } }));
    expect(registry.animal(sheep.id)!.current).toBe("sleep");
    expect(registry.object(sheep.id)!.position.x).toBeCloseTo(0.1);
    expect(registry.shadowRevision).toBe(revision);
    // It lies down over most of a second, and at once after a seek.
    const body = registry.object(sheep.id)!.getObjectByName("body")!, easing = body.position.y;
    registry.settle();
    draw(at(0.1, 0, { animal: { species: "animal.sheep", mode: "graze" } }));
    registry.settle();
    draw(at(0.1, 0, { animal: { species: "animal.sheep", mode: "sleep" } }));
    expect(body.position.y).toBeLessThan(easing - 0.1);
    store.entities.delete(sheep.id);
    registry.sync(store, interp, 1 / 60, 0);
    expect([...registry.movers()]).toEqual([]);
  });

  it("wears the wool that is left", async () => {
    const { lib, draw } = await viewer();
    draw(at(0, 0));
    await lib.get("animal.sheep");
    const fleece = (quantity: number) => {
      const root = draw(at(0, 0, { resource: { ...sheep.resource!, quantity } }));
      return ["fleece_partial", "fleece_full"].map((name) => root.getObjectByName(name)!.visible);
    };
    expect([3, 1, 0].map(fleece)).toEqual([[true, true], [true, false], [false, false]]);
  });
});

describe("an old lighthouse", () => {
  const ID = "ent_lighthouse", stages = world.restorations![0]!.stages;
  const tower = (stage: number): Entity => ({
    id: ID, kind: "structure", assetId: stages[stage]!.assetId, label: "old lighthouse", transform: { position: { x: 91.5, y: 5, z: 60.5 }, yaw: 0 }, restoration: { stage, stages: 4, wants: stages[stage]!.wants },
  });
  /** How tall it is drawn, in metres. */
  const tall = (o: Object3D) => new Box3().setFromObject(o).max.y - 5;
  async function site() {
    const v = await viewer();
    v.registry.restorations = world.restorations;
    const show = (simMillis: number, stage: number) => {
      v.store.simMillis = simMillis;
      v.interp.onHeartbeat({ tick: simMillis / 100, simMillis } as never, simMillis);
      vi.spyOn(v.interp, "renderTime", "get").mockReturnValue(simMillis);
      return draw(tower(stage));
    };
    const { draw } = v;
    show(1000, 0);
    await v.lib.get(stages[0]!.assetId);
    return { ...v, show };
  }

  it("keeps its look until the dust hides it and the new model is there, and is never gone", async () => {
    const { lib, registry, show, delay } = await site();
    const loaded = delay(stages[1]!.assetId), low = tall(show(1100, 0));
    expect(tall(show(2000, 1))).toBeCloseTo(low);
    // The dust is thick by now, and the model has not come yet.
    expect(tall(show(2600, 1))).toBeCloseTo(low);
    expect(registry.standOf(ID)!.high).toBeGreaterThan(low);
    loaded();
    await lib.get(stages[1]!.assetId);
    const revision = registry.shadowRevision;
    expect(tall(show(2700, 1))).toBeGreaterThan(low + 0.5);
    expect(registry.shadowRevision).toBeGreaterThan(revision);
  });

  it("changes behind the dust when the model is there at once, and without a wait after a seek", async () => {
    const { lib, registry, show } = await site();
    for (const s of stages) await lib.get(s.assetId);
    const low = tall(show(1100, 0));
    show(2000, 1);
    await Promise.resolve();
    expect(tall(show(2300, 1))).toBeCloseTo(low);
    const base = tall(show(2500, 1));
    expect(base).toBeGreaterThan(low);
    registry.settle();
    show(90_000, 2);
    await Promise.resolve();
    expect(tall(show(90_016, 2))).toBeGreaterThan(base);
  });

  it("still changes when a seek comes while the new model is on its way", async () => {
    const { lib, registry, show, delay } = await site();
    const loaded = delay(stages[1]!.assetId), low = tall(show(1100, 0));
    show(2000, 1);
    registry.settle();
    expect(tall(show(2016, 1))).toBeCloseTo(low);
    loaded();
    await lib.get(stages[1]!.assetId);
    expect(tall(show(2032, 1))).toBeGreaterThan(low + 0.5);
  });

  it("has a lamp at the top once it is finished, and not a moment before one sees that", async () => {
    const { lib, registry, show } = await site();
    const at = new Vector3();
    show(1100, 3);
    await lib.get(stages[3]!.assetId);
    expect(registry.beacon(at)).toBeUndefined();
    show(1700, 3);
    show(3000, 4);
    expect(registry.beacon(at)).toBeUndefined();
    await lib.get(stages[4]!.assetId);
    show(3600, 4);
    expect(registry.beacon(at)).toBe(at);
    expect([at.x, at.z].map((v) => Math.round(v * 2) / 2)).toEqual([91.5, 60.5]);
    expect(at.y).toBeGreaterThan(5 + 7);
  });
});

describe("a dog", () => {
  const dog = (animal: Partial<NonNullable<Entity["animal"]>> = {}, z = 0): Entity =>
    ({ id: "ent_stray000001", kind: "animal", assetId: "animal.dog", transform: { position: { x: 0, y: 0, z }, yaw: 0 }, animal: { species: "animal.dog", mode: "watch", trust: "friend", ...animal } });
  const twig = { itemType: "material.twig", position: { x: 5, y: 0, z: 3 } };

  /** The dog, and a creature that is about to let go of a stick for it, at so many milliseconds of the world. */
  async function play() {
    const v = await viewer();
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    actor.transform = { position: { x: 0, y: 0, z: 1.6 }, yaw: Math.PI };
    const show = (now: number, animal: Partial<NonNullable<Entity["animal"]>>, throws = false, seconds = 1 / 60) => {
      const { activity: _, ...still } = actor;
      const e: Entity = throws ? { ...still, activity: { commandId: "cmd_throw0001", kind: "handle_animal", how: "throw", phase: "perform", progress: 0.9, startedTick: 0, targetEntityId: "ent_stray000001" } } : still;
      v.store.simMillis = now;
      v.store.entities.set(e.id, e);
      v.store.entities.set("ent_stray000001", dog(animal));
      v.interp.onSnapshot({ ...WorldSnapshotFixtures["island-midmorning"]!, simMillis: now, entities: [e, dog(animal)] }, now);
      v.interp.visuals.set(e.id, { ...e.transform.position, yaw: Math.PI, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: throws ? "material.twig" : undefined, activity: e.activity });
      v.registry.sync(v.store, v.interp, seconds, 0);
    };
    show(0, {});
    await Promise.all(["animal.dog", actor.assetId, "item.material.twig", "curio.shell"].map((id) => v.lib.get(id)));
    show(0, {});
    const thrown = () => v.registry.group.getObjectByName("thrown")?.children.filter((o) => o.visible) ?? [];
    const loaded = () => new Promise((done) => setTimeout(done));
    return { ...v, actor, show, thrown, loaded, mouth: () => v.registry.object("ent_stray000001")!.getObjectByName("mouth")! };
  }

  it("holds what it carries between its teeth, and lets go of it", async () => {
    const { show, mouth, loaded, registry } = await play();
    show(100, { carries: "material.twig" });
    await loaded();
    expect(mouth().children).toHaveLength(1);
    registry.object("ent_stray000001")!.updateWorldMatrix(true, true);
    const size = new Box3().setFromObject(mouth()).getSize(new Vector3());
    // Across the mouth, wider than the muzzle.
    expect(size.x).toBeGreaterThan(size.z);
    expect(size.x).toBeGreaterThan(0.5);
    show(200, { carries: "curio.shell" });
    await loaded();
    expect(mouth().children).toHaveLength(1);
    show(300, {});
    expect(mouth().children).toHaveLength(0);
  });

  it("sees a stick leave the creature's paw and lie where the world says, until it is in its mouth", async () => {
    const { show, thrown, loaded } = await play();
    show(1000, {}, true);
    show(1100, { after: twig });
    await loaded();
    show(1100, { after: twig });
    const [stick] = thrown();
    // It begins where the paw is.
    expect(stick!.position.z).toBeGreaterThan(0.6);
    expect(Math.abs(stick!.position.x)).toBeLessThan(0.8);
    show(1400, { after: twig, mode: "run" });
    expect(stick!.position.y).toBeGreaterThan(0.6);
    show(3000, { after: twig, mode: "run" });
    expect(stick!.position.toArray()).toEqual([5, 0, 3]);
    show(3100, { carries: "material.twig", mode: "run" });
    expect(thrown()).toEqual([]);
  });

  it("finds it on the ground already when the page opens late", async () => {
    const { show, thrown, loaded, registry } = await play();
    registry.settle();
    show(5000, { after: twig });
    await loaded();
    show(5000, { after: twig });
    expect(thrown()[0]!.position.toArray()).toEqual([5, 0, 3]);
  });

  it("shows nothing of an animal before its moment is drawn", async () => {
    const { registry, store, show, mouth, interp } = await play();
    show(1000, {});
    // The stream is ahead of the picture.
    store.simMillis = 1200;
    store.entities.set("ent_stray000001", dog({ carries: "curio.shell", mode: "sleep" }));
    registry.sync(store, interp, 1 / 60, 0);
    expect(interp.renderTime).toBeLessThan(1200);
    expect(registry.animal("ent_stray000001")!.current).toBe("watch");
    expect(mouth().children).toHaveLength(0);
  });

  it("knows the place over its head, for hearts", async () => {
    const { registry } = await play();
    const over = registry.overHead("ent_stray000001", new Vector3())!;
    expect(over.y).toBeGreaterThan(0.8);
    expect(over.z).toBeGreaterThan(0.2);
    expect(registry.overHead("ent_none", new Vector3())).toBeUndefined();
  });
});

describe("authoritative workshop models", () => {
  it("uses only the job, never the deadline, to select a variant", () => {
    expect(stationVariant(placed)).toBe("ready");
    expect(stationVariant({ ...placed, job: { ...placed.job!, state: "running" } })).toBe("working");
    expect(stationVariant(EntityFixtures.bed!)).toBe("idle");
  });

  it.each(["station.kiln", "station.still"])("loads %s after readiness and switches back on collection and reload", async assetId => {
    const { lib, registry, delay, draw } = await viewer();
    const release = delay(assetId);
    const ready = { ...placed, assetId, placedItemType: assetId };
    const running: Entity = { ...ready, job: { ...ready.job!, state: "running" } };
    const root = draw(running);
    const visible = () => ["idle", "working", "ready"].filter(name => root.getObjectByName(name)!.visible);
    draw(ready);
    release();
    await lib.get(assetId);
    expect(visible()).toEqual(["ready"]);
    const idle = { ...ready };
    delete idle.job;
    draw(idle);
    expect(visible()).toEqual(["idle"]);
    const revision = registry.shadowRevision;
    draw(running);
    expect(visible()).toEqual(["working"]);
    expect(registry.shadowRevision).toBeGreaterThan(revision);
    draw(ready);
    expect(visible()).toEqual(["ready"]);
    expect(registry.warnings).toEqual([]);
    expect(lib.warnings).toEqual([]);
  });

  it("picks the long side of the rotated bench at its authoritative anchor", async () => {
    const { lib, registry, draw } = await viewer();
    const bench: Entity = { ...placed, assetId: "station.workbench", placedItemType: "station.workbench",
      transform: { position: { x: 0.5, y: 1, z: 2.75 }, yaw: Math.PI / 2 },
      construction: { ...placed.construction!, footprint: { width: 3, depth: 2 }, rotation: 1 } };
    delete bench.job;
    const root = draw(bench);
    await lib.get(bench.assetId);
    registry.group.updateMatrixWorld(true);
    expect(root.position.toArray()).toEqual([0.5, 1, 2.75]);
    expect(root.rotation.y).toBeCloseTo(Math.PI / 2);
    const pick = (x: number, z: number) => registry.pick(new Raycaster(new Vector3(x, 4, z), new Vector3(0, -1, 0)));
    expect(pick(0.5, 3.35)).toBe(bench.id);
    expect(pick(1.1, 2.75)).toBeUndefined();
  });

  it.each(["material.torch", "material.candle", "furniture.paper_lantern"])("keeps the placed %s lamp on under the roof by day, outshone by the sun", async assetId => {
    const { lib, registry, draw } = await viewer();
    const e: Entity = { ...placed, assetId, placedItemType: assetId,
      construction: { ...placed.construction!, footprint: { width: 1, depth: 1 } },
      transform: { position: { x: 0.25, y: 1, z: 2.25 }, yaw: 0 } };
    delete e.job;
    const root = draw(e);
    await lib.get(assetId);
    const lamps = [...registry.lamps()];
    expect(lamps.map(({ anchor }) => anchor)).toEqual([root.getObjectByName("flame")]);
    expect(lamps[0]!.intensity).toBeGreaterThan(0);
    expect(lamps[0]!.strength).toBeCloseTo(0.15, 9);
    draw(e, 1);
    expect(lamps[0]!.strength).toBe(1);
    draw({ ...e, placedItemType: "decoration" }, 0);
    expect(lamps[0]!.strength).toBe(0);
  });

  it("turns the working model toward the sampled target without moving the entity", async () => {
    const { lib, registry, draw, interp } = await viewer();
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    const root = draw(actor);
    await lib.get(actor.assetId);
    const activity = { commandId: "cmd_dig00001", startedTick: 1, kind: "dig", phase: "perform", progress: 0.5,
      targetPosition: { x: 1.5, y: 0.75, z: 2.5 } } as const;
    const pose = { ...actor.transform.position, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, activity, heldItem: undefined };
    interp.visuals.set(actor.id, pose);
    for (let i = 0; i < 30; i++) draw(actor);
    expect(root.rotation.y).toBe(0);
    expect(registry.creature(actor.id)!.root.rotation.y).toBeCloseTo(Math.PI / 2, 2);
    interp.visuals.set(actor.id, { ...pose, activity: undefined });
    for (let i = 0; i < 30; i++) draw(actor);
    expect(registry.creature(actor.id)!.root.rotation.y).toBeCloseTo(0, 2);
  });

  it.each([0, 1, 2, 3] as const)("draws a sleeper in the bed turned %i quarters and leaves its entity where the server has it", async (rotation) => {
    const { lib, registry, draw, interp } = await viewer();
    const bed: Entity = structuredClone(EntityFixtures.bed!);
    bed.construction!.rotation = rotation;
    const at = objectStance(bed.construction!, registry.volume);
    bed.transform = { position: { x: at.x, y: at.y, z: at.z }, yaw: at.yaw };
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    actor.creature!.asleep = true;
    const beside = { x: at.x - 0.75 * Math.cos(at.yaw), y: at.y, z: at.z + 0.75 * Math.sin(at.yaw) };
    const pose = { ...beside, yaw: 0.4, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: undefined, activity: undefined };
    interp.visuals.set(actor.id, { ...pose, activity: { commandId: "cmd_sleep001", startedTick: 1, kind: "sleep", phase: "perform", progress: 0.1, targetEntityId: bed.id } });
    draw(bed);
    draw(actor);
    await Promise.all([lib.get(actor.assetId), lib.get(bed.assetId)]);
    const root = draw(actor);
    const drawn = () => {
      registry.group.updateMatrixWorld(true);
      return { body: root.getObjectByName("body")!.getWorldPosition(new Vector3()), head: root.getObjectByName("sprout")!.getWorldPosition(new Vector3()) };
    };
    // Seen asleep the first time: in bed at once, its crown toward the headboard (the bed's −Z side).
    expect(registry.creature(actor.id)!.current).toBe("sleep");
    const { body, head } = drawn();
    expect(body.y).toBeGreaterThan(at.y + 0.4);
    const toHead = new Vector3(-Math.sin(at.yaw), 0, -Math.cos(at.yaw));
    expect(head.clone().sub(body).normalize().dot(toHead)).toBeGreaterThan(0.8);
    expect(Math.hypot(body.x - at.x, body.z - at.z)).toBeLessThan(0.8);
    expect(root.position.toArray()).toEqual([beside.x, beside.y, beside.z]);
    expect(root.rotation.y).toBe(0.4);
    // Awake: back on its feet at the server's position.
    actor.creature!.asleep = false;
    interp.visuals.set(actor.id, pose);
    for (let i = 0; i < 90; i++) draw(actor);
    const up = registry.creature(actor.id)!.root;
    expect(up.position.length()).toBeLessThan(1e-6);
    expect(up.rotation.y).toBeCloseTo(0, 6);
  });

  it("keeps a climber at its own height on the rungs, not on the floor under them", async () => {
    const { lib, registry, draw, interp } = await viewer();
    const { ground } = fixture((set) => floor(set), []);
    registry.ground = ground;
    registry.volume = ground.store.volume;
    const { origin, blockMeters } = registry.volume;
    const ladder: Entity = { ...structuredClone(EntityFixtures.bed!), id: "ent_000060", assetId: "furniture.ladder", placedItemType: "furniture.ladder", affordances: ["inspect"],
      construction: { anchor: { x: 6, y: 4, z: 6 }, footprint: { width: 1, depth: 1 }, rotation: 1, state: "complete", progress: 1 } };
    const at = objectStance(ladder.construction!, registry.volume);
    ladder.transform = { position: { x: at.x, y: at.y, z: at.z }, yaw: at.yaw };
    expect(ground.supportBelow(at.x, at.y + blockMeters, at.z)!.topY).toBe(origin.y + 4 * blockMeters);
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    const pose = { x: at.x, y: at.y + 0.3, z: at.z, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: undefined, activity: undefined };
    interp.visuals.set(actor.id, pose);
    draw(ladder);
    draw(actor);
    await lib.get(actor.assetId);
    const root = draw(actor);
    expect(root.position.y).toBe(pose.y);
    // Between two steps.
    expect(registry.creature(actor.id)!.current).toBe("climb");
    // Stepping off, it comes down with the step instead of dropping to the floor at the cell's edge.
    for (const y of [at.y + 0.22, at.y + 0.1, at.y]) {
      interp.visuals.set(actor.id, { ...pose, x: at.x + 0.75 * blockMeters, y });
      expect(draw(actor).position.y).toBe(y);
    }
    // Down, the floor holds it as anywhere else: no more floating beside a ladder.
    interp.visuals.set(actor.id, { ...pose, x: at.x + 0.75 * blockMeters });
    expect(draw(actor).position.y).toBe(at.y);
    interp.visuals.set(actor.id, pose);
    draw(actor);
    // Off the rungs again, the floor holds it.
    interp.visuals.set(actor.id, { ...pose, x: at.x + 1 });
    expect(draw(actor).position.y).toBe(at.y);
  });

  it("walks a creature up a step and down again on a slope, with its position left alone", async () => {
    const { registry, draw, interp } = await viewer();
    // The floor at y = 0 and one block more from x = 1 to 3.
    const { ground } = fixture((set) => {
      floor(set);
      for (let x = 10; x < 14; x++) for (let z = 0; z < 32; z++) set(x, 4, z, "stone");
    }, []);
    registry.ground = ground;
    registry.volume = ground.store.volume;
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    const activity = { commandId: "cmd_walk0001", kind: "move_to", phase: "approach", progress: 0, startedTick: 1 } as const;
    actor.activity = activity;
    const heights = new Map<number, number>();
    const walk = (x: number) => {
      const y = x >= 1 && x < 3 ? 0.5 : 0;
      const pose = { x, y, z: 0.25, yaw: Math.PI / 2, speed: 1.2, visualSpeed: 1.2, catchingUp: false, heldItem: undefined, activity };
      actor.transform = { position: { x, y, z: 0.25 }, yaw: Math.PI / 2 };
      interp.onSnapshot(parse("WorldSnapshot", { ...WorldSnapshotFixtures["island-midmorning"], entities: [actor] }), 0);
      interp.visuals.set(actor.id, pose);
      const root = draw(actor);
      heights.set(Math.round(x * 100), root.position.y);
      // Its place on the ground, which the server set, is where it is drawn, and its own state is untouched.
      expect([root.position.x, root.position.z]).toEqual([x, 0.25]);
      expect(interp.visuals.get(actor.id)).toEqual(pose);
      return root;
    };
    let last = 0, most = 0;
    for (let i = 0; i <= 200; i++) {
      const { y } = walk(i * 0.02).position;
      most = Math.max(most, Math.abs(y - last));
      last = y;
    }
    // Never the half metre in one frame: at most its slope, 1.6, times the 2 cm it walked.
    expect(most).toBeLessThan(0.033);
    expect([heights.get(70), heights.get(120), heights.get(298), heights.get(340)]).toEqual([0, 0.5, 0.5, 0]);
    expect(heights.get(100)).toBeGreaterThan(0.35);
    // After a seek it stands where it is.
    walk(2.98);
    registry.settle();
    expect(walk(3.1).position.y).toBe(0);
  });

  it("keeps the displayed dig and its tool together even if the creature loads during the next dig", async () => {
    const { lib, delay, registry, store, interp } = await viewer();
    const dig = (name: string, startedTick: number) => {
      const e = structuredClone(EntityFixtures["creature-with-inventory"]!);
      e.creature!.heldItem = `tool.${name}`;
      e.activity = { commandId: `cmd_dig0${name}`, kind: "dig", phase: "perform", progress: 0.5, startedTick };
      return e;
    };
    const spade = dig("spade", 10), pick = dig("pick", 12);
    const release = delay(spade.assetId);
    await Promise.all([lib.get("item.tool.spade"), lib.get("item.tool.pick")]);
    const snap = parse("WorldSnapshot", { ...WorldSnapshotFixtures["island-midmorning"], entities: [spade], tick: 10, simMillis: 1000 });
    store.applySnapshot(snap);
    interp.onSnapshot(snap, 1000);
    const drawAt = (wall: number) => {
      interp.update(wall, 16);
      registry.sync(store, interp, 1 / 60, 0);
    };
    drawAt(1000);
    const delta = parse("EntityDelta", { worldId: snap.worldId, epoch: snap.epoch, tick: 12, simMillis: 1200,
      baseRevision: snap.revision, revision: snap.revision + 1, upserts: [pick],
      poses: [{ entityId: pick.id, transform: pick.transform, speedMetersPerSecond: 0, activity: pick.activity }] });
    store.applyDelta(delta);
    interp.onDelta(delta, 1200);
    drawAt(1200);
    expect(interp.renderTime).toBe(1050);
    expect(interp.visuals.get(pick.id)!.activity?.commandId).toBe("cmd_dig0spade");
    expect(store.entities.get(pick.id)!.creature!.heldItem).toBe("tool.pick");
    release();
    await lib.get(spade.assetId);
    await Promise.resolve();
    const hand = registry.object(pick.id)!.getObjectByName("grip_r")!;
    expect(hand.children).toHaveLength(1);
    expect(hand.getObjectByName("spade")).toBeDefined();
    drawAt(1349);
    await Promise.resolve();
    expect(hand.getObjectByName("spade")).toBeDefined();
    drawAt(1350);
    await Promise.resolve();
    expect(interp.visuals.get(pick.id)!.activity?.commandId).toBe("cmd_dig0pick");
    expect(hand.children).toHaveLength(1);
    expect(hand.getObjectByName("pick")).toBeDefined();

    // A sampled empty hand must also win over a newer tool in the store.
    const idle = { ...snap, entities: [EntityFixtures["creature-with-inventory"]!] };
    store.applySnapshot(idle);
    interp.onSnapshot(idle, 1000);
    store.applyDelta(delta);
    interp.onDelta(delta, 1200);
    drawAt(1200);
    await Promise.resolve();
    expect(hand.children).toHaveLength(0);
  });

  it("attaches the selected grip to the animated paw, discarding late loads and cleared tools", async () => {
    const { lib, delay, draw } = await viewer();
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    actor.creature!.heldItem = "tool.axe";
    const release = delay("item.tool.axe");
    const root = draw(actor);
    await lib.get(actor.assetId);
    draw(actor);
    actor.creature!.heldItem = "tool.pick";
    draw(actor);
    await lib.get("item.tool.pick");
    release();
    await lib.get("item.tool.axe");
    const hand = root.getObjectByName("grip_r")!;
    expect(hand.children).toHaveLength(1);
    const pick = hand.children[0]!;
    expect(pick.getObjectByName("pick")).toBeDefined();
    const { x, y, z } = lib.definition("item.tool.pick")!.attachmentPoints[0]!.position;
    const grip = hand.worldToLocal(pick.localToWorld(new Vector3(x, y, z)));
    expect(grip.length()).toBeLessThan(1e-6);
    // The handle should project forward from the paw, clear of the forearm.
    const shaft = hand.worldToLocal(pick.localToWorld(new Vector3(x, y + 0.5, z)));
    expect(shaft.z).toBeGreaterThan(0.4);
    delete actor.creature!.heldItem;
    draw(actor);
    expect(hand.children).toHaveLength(0);
  });
});

describe("a door", () => {
  const activity = { commandId: "cmd_walk0001", kind: "move_to", phase: "approach", progress: 0, startedTick: 1 } as const;

  /** A door turned `rotation` quarters on a floor at y = 0, and a creature drawn at a point of the door's own frame. */
  async function doorway(rotation: 0 | 1 | 2 | 3, state: "complete" | "building" = "complete") {
    const v = await viewer();
    const { ground } = fixture((set) => floor(set), []);
    v.registry.ground = ground;
    v.registry.volume = ground.store.volume;
    const door: Entity = { ...structuredClone(EntityFixtures.bed!), id: "ent_000032", assetId: "furniture.door", placedItemType: "furniture.door", affordances: ["inspect"],
      construction: { anchor: { x: 14, y: 4, z: 14 }, footprint: { width: 2, depth: 1 }, rotation, state, progress: 1 } };
    const at = objectStance(door.construction!, v.registry.volume);
    door.transform = { position: { x: at.x, y: at.y, z: at.z }, yaw: at.yaw };
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    /** `dz` is the way it walks through the doorway, 0 to stand. */
    const place = (x: number, z: number, dz: number, to?: { id: string; z: number }) => {
      const yaw = at.yaw + (dz < 0 ? Math.PI : 0);
      const world = (z: number) => ({ x: at.x + x * Math.cos(at.yaw) + z * Math.sin(at.yaw), y: at.y, z: at.z - x * Math.sin(at.yaw) + z * Math.cos(at.yaw) });
      const position = world(z);
      actor.transform = { position, yaw };
      const { activity: _, ...still } = actor;
      const e: Entity = dz === 0 ? still : { ...still, activity: { ...activity, ...(to ? { targetEntityId: to.id } : {}) } };
      const { construction: _c, ...loose } = door;
      const target: Entity[] = to ? [{ ...loose, id: to.id, assetId: "furniture.stool", transform: { position: world(to.z), yaw: 0 } }] : [];
      v.interp.onSnapshot({ ...WorldSnapshotFixtures["island-midmorning"]!, simMillis: 0, entities: [door, e, ...target] }, 0);
      v.interp.visuals.set(actor.id, { ...position, yaw, speed: 0, visualSpeed: dz === 0 ? 0 : 1.2, catchingUp: false, heldItem: undefined, activity: e.activity });
      v.store.entities.set(actor.id, e);
      v.store.entities.set(door.id, door);
    };
    place(0.25, 8, 0);
    const frame = (dt = 1 / 60, lab?: { playing: boolean; played: number }) => v.registry.sync(v.store, v.interp, dt, 0, lab);
    frame();
    await Promise.all([v.lib.get(door.assetId), v.lib.get(actor.assetId)]);
    const root = v.registry.object(door.id)!;
    const node = root.getObjectByName("leaf")!;
    frame();
    /** The middle of the leaf in the door's own frame. */
    const middle = () => {
      root.updateWorldMatrix(true, true);
      const p = root.worldToLocal(new Box3().setFromObject(node).getCenter(new Vector3()));
      return { x: p.x, z: p.z };
    };
    return { ...v, door, root, node, place, frame, middle, at };
  }

  it.each([0, 1, 2, 3] as const)("swings its leaf back against the wall for a creature and leaves its frame and its place alone, turned %i quarters", async (rotation) => {
    const { registry, door, root, node, place, frame, middle, at } = await doorway(rotation);
    const frameNode = root.getObjectByName("frame")!;
    const authored = { leaf: node.position.toArray(), frame: frameNode.matrix.toArray() };
    expect(middle().x).toBeCloseTo(0, 6);
    for (const dz of [-1, 1]) {
      const revision = registry.shadowRevision;
      for (let i = 0; i < 40; i++) {
        place(0.25, -dz * (1 - i * 0.02), dz);
        frame();
      }
      // On the far side of the wall, on its hinge's side of the doorway.
      expect(middle().z * dz).toBeGreaterThan(0.3);
      expect(middle().x).toBeLessThan(-0.6);
      expect(registry.shadowRevision).toBeGreaterThan(revision);
      expect(root.position.toArray()).toEqual([at.x, at.y, at.z]);
      expect(root.rotation.y).toBe(at.yaw);
      expect(frameNode.matrix.toArray()).toEqual(authored.frame);
      // Picked where it is drawn.
      const p = root.localToWorld(new Vector3(middle().x, 1, middle().z));
      expect(registry.pick(new Raycaster(p.clone().setY(9), new Vector3(0, -1, 0)))).toBe(door.id);
      place(0.25, dz * 6, dz);
      for (let i = 0; i < 120; i++) frame();
      expect(node.position.toArray()).toEqual(authored.leaf);
      expect(Math.abs(node.rotation.y)).toBe(0);
      const still = registry.shadowRevision;
      for (let i = 0; i < 5; i++) frame();
      expect(registry.shadowRevision).toBe(still);
    }
  });

  it.each([["animal.dog", "friend", true], ["animal.sheep", undefined, false]] as const)("opens for a dog that goes through and for no sheep: %s", async (species, trust, opens) => {
    const { store, interp, frame, node, door, at, place } = await doorway(0);
    place(0.25, 8, 0);
    let most = 0;
    for (let i = 0; i < 40; i++) {
      const position = { x: at.x, y: at.y, z: at.z - 1.5 + i * 0.04 };
      const animal: Entity = { id: "ent_000210", kind: "animal", assetId: species, transform: { position, yaw: 0 }, animal: { species, mode: "walk", ...(trust ? { trust } : {}) } };
      store.entities.set(animal.id, animal);
      interp.onSnapshot({ ...WorldSnapshotFixtures["island-midmorning"]!, simMillis: 0, entities: [door, animal] }, 0);
      interp.visuals.set(animal.id, { ...position, yaw: 0, speed: 1.1, visualSpeed: 1.1, catchingUp: false, heldItem: undefined, activity: undefined });
      frame();
      most = Math.max(most, Math.abs(node.rotation.y));
    }
    if (opens) expect(most).toBeGreaterThan(1.2);
    // It stands in the doorway all the same, in this test, but no sheep ever goes in.
    else expect(most).toBe(0);
  });

  it("stays as authored until it is built", async () => {
    const { node, place, frame } = await doorway(0, "building");
    const authored = node.position.toArray();
    place(0.25, 0, 1);
    for (let i = 0; i < 60; i++) frame();
    expect(node.position.toArray()).toEqual(authored);
    expect(node.rotation.y).toBe(0);
  });

  it("stays shut for a creature on its way to an object just short of it, and opens for one behind it", async () => {
    const { place, frame, node } = await doorway(1);
    const walk = (z: number) => {
      place(0.25, -4, 0);
      for (let i = 0; i < 120; i++) frame();
      let most = 0;
      for (let i = 0; i < 40; i++) {
        place(0.25, -1.5 + i * 0.02, 1, { id: "ent_000050", z });
        frame();
        most = Math.max(most, Math.abs(node.rotation.y));
      }
      return most;
    };
    expect(walk(-0.4)).toBe(0);
    expect(walk(2)).toBeGreaterThan(1);
  });

  it("goes to the other side of a wall or an object in its way", async () => {
    const { registry, door, store, place, frame, middle } = await doorway(0);
    const chest: Entity = { ...structuredClone(door), id: "ent_000040", assetId: "furniture.table", placedItemType: "furniture.table",
      construction: { ...door.construction!, anchor: { x: 12, y: 4, z: 15 }, footprint: { width: 2, depth: 2 } } };
    const pass = () => {
      registry.settle();
      place(0.25, -5, 0);
      frame(2);
      for (let i = 0; i < 60; i++) {
        place(0.25, Math.min(0, -2.2 + i * 0.04), 1);
        frame();
      }
      return middle().z;
    };
    expect(pass()).toBeGreaterThan(0.3);
    store.entities.set(chest.id, chest);
    frame();
    expect(pass()).toBeLessThan(-0.3);
    store.entities.delete(chest.id);
    registry.ground = fixture((set) => {
      floor(set);
      for (let y = 4; y < 9; y++) set(13, y, 15, "stone");
    }, []).ground;
    expect(pass()).toBeLessThan(-0.3);
  });

  it("is open or shut at once after a seek, still while the lab is paused, and swings through a fast replay", async () => {
    const { registry, place, frame, node, middle } = await doorway(2);
    const wait = () => { for (let i = 0; i < 120; i++) frame(); };
    wait();
    registry.settle();
    place(0.25, 0.5, -1);
    frame();
    expect(middle().z).toBeLessThan(-0.3);
    const open = node.rotation.y;
    // Paused, nothing moves it, but its own steps do.
    place(0.25, 6, 0);
    for (let i = 0; i < 90; i++) frame(1 / 60, { playing: false, played: 0 });
    expect(node.rotation.y).toBe(open);
    for (let i = 0; i < 14; i++) frame(1 / 60, { playing: false, played: 0.1 });
    expect(Math.abs(node.rotation.y)).toBeLessThan(Math.abs(open));
    expect(node.rotation.y).not.toBe(0);
    wait();
    expect(Math.abs(node.rotation.y)).toBe(0);
    // Every batch of a lab that plays fast is a seek: it swings, once.
    const fast = () => frame(1 / 60, { playing: true, played: 1 / 60 });
    registry.settle();
    place(0.25, 6, 0);
    fast();
    registry.settle();
    place(0.25, 0, -1);
    fast();
    const first = Math.abs(node.rotation.y);
    expect(first).toBeGreaterThan(0);
    expect(first).toBeLessThan(0.1);
    registry.settle();
    place(0.25, 6, 0);
    fast();
    expect(Math.abs(node.rotation.y)).toBeGreaterThan(first);
    // Where the lab stops, it is shut at once.
    frame(1 / 60, { playing: false, played: 0 });
    expect(Math.abs(node.rotation.y)).toBe(0);
  });

  it("is in the right state at once each time, for a tab that wakes and then gets its snapshot, or two quick seeks", async () => {
    const { registry, place, frame, node } = await doorway(2);
    const turn = () => Math.abs(node.rotation.y);
    for (let i = 0; i < 90; i++) frame();
    // Awake, it draws what it had. The snapshot of where the creature is now comes some frames later.
    registry.settle();
    place(0.25, 6, 0);
    frame(0.25);
    expect(turn()).toBe(0);
    for (let i = 0; i < 6; i++) frame();
    registry.settle();
    place(0.25, 0, -1);
    frame();
    const open = turn();
    expect(open).toBeGreaterThan(3);
    frame();
    expect(turn()).toBe(open);
    registry.settle();
    place(0.25, 6, 0);
    frame();
    expect(turn()).toBe(0);
  });
});

/** A 2 × 2 pool, wb_pond, filled from the stone floor (layer 4) up to `levelMm`. */
function pond(levelMm: number) {
  const { origin, blockMeters } = rulesFor(DEFAULT_SIZE, DEFAULT_ORIGIN).volume;
  const top = Math.floor((levelMm / 1000 - origin.y) / blockMeters);
  return fixture((set) => {
    floor(set);
    for (let y = 4; y <= top; y++) for (const [x, z] of [[4, 4], [5, 4], [4, 5], [5, 5]] as const) set(x, y, z, "water");
  }, [body("wb_pond", { x: 4, y: 4, z: 4 }, levelMm)]).ground;
}

describe("a house that is open", () => {
  const door: Entity = { ...EntityFixtures.bed!, id: "ent_000901", assetId: "furniture.door", placedItemType: "furniture.door",
    construction: { ...EntityFixtures.bed!.construction!, state: "complete", anchor: { x: 40, y: 20, z: 40 }, footprint: { width: 2, depth: 1 }, rotation: 1 } };
  const half = OPENING_SECONDS / 2;

  it("takes a door with its wall out of the picture and brings it back, with its shadow there all the time", async () => {
    const { lib, registry, draw } = await viewer();
    draw(door);
    await lib.get(door.assetId);
    const root = draw(door), meshes: Mesh[] = [];
    root.traverse((o) => { if ((o as Mesh).isMesh) meshes.push(o as Mesh); });
    const usual = meshes.map((m) => m.material), revision = registry.shadowRevision, sun = new Layers(), eye = new Layers();
    sun.enable(SHADOW_LAYER);
    const seen = () => meshes.map((m) => m.layers.test(eye)), shades = () => meshes.every((m) => m.layers.test(sun));
    registry.conceal(undefined, half);
    expect(meshes.map((m) => m.material)).toEqual(usual);

    const wall = (x: number, y: number, z: number) => x === 40 && y >= 20 && (z === 40 || z === 41);
    registry.conceal(wall, half);
    expect(meshes.every((m, i) => m.material !== usual[i])).toBe(true);
    expect(seen()).not.toContain(false);
    registry.conceal(wall, half);
    expect(seen()).not.toContain(true);
    expect(shades()).toBe(true);
    const ray = new Raycaster(root.position.clone().add(new Vector3(5, 1, 0)), new Vector3(-1, 0, 0));
    registry.group.updateMatrixWorld(true);
    expect(registry.pick(ray)).toBeUndefined();

    registry.conceal(undefined, half);
    expect(seen()).not.toContain(false);
    registry.conceal(undefined, half);
    expect(meshes.map((m) => m.material)).toEqual(usual);
    expect(registry.pick(ray)).toBe(door.id);
    expect(registry.shadowRevision).toBe(revision);
  });

  it("knows the cells of the doors, and leaves what stands beside them", async () => {
    const { lib, registry, draw } = await viewer();
    draw(door);
    const bed = draw({ ...EntityFixtures.bed!, construction: { ...EntityFixtures.bed!.construction!, anchor: { x: 41, y: 20, z: 40 } } });
    await Promise.all([lib.get(door.assetId), lib.get(EntityFixtures.bed!.assetId)]);
    const cells = [...registry.fixtures()];
    expect(cells).toHaveLength(12);
    expect(new Set(cells.map(({ x, z }) => `${x},${z}`))).toEqual(new Set(["40,40", "40,41"]));
    registry.conceal((x) => x === 40, 1);
    bed.traverse((o) => expect(o.layers.isEnabled(0)).toBe(true));
  });
});

describe("fishing", () => {
  const cell = { x: 4, y: 5, z: 4 };
  const angler = { ...structuredClone(EntityFixtures["creature-with-inventory"]!), transform: { position: { x: -1, y: 1, z: 1.25 }, yaw: 0 } };
  delete angler.activity;
  delete angler.creature!.heldItem;
  const casts = (name: string, startedTick: number): Activity => ({ commandId: `cmd_cast${name}`, kind: "fish", phase: "perform", progress: 0.5, startedTick, targetPosition: { x: -1.75, y: 0.75, z: -1.75 } });
  const ended = (name: string, tick: number, itemType?: string): WorldEvent => ({ seq: tick, worldId: "wld_island", tick, simMillis: tick * 100, wallUnixMillis: 0, actorId: angler.id, subjectIds: [angler.id], correlationId: `cmd_cast${name}`,
    payload: { type: "fished", bodyId: "wb_pond", cell, ...(itemType ? { itemType } : {}) } });

  async function bank(levelMm = 875) {
    const v = await viewer();
    v.registry.ground = pond(levelMm);
    v.registry.volume = v.registry.ground.store.volume;
    /** Draws the world at a tick, as after a seek to it, until the models are there and the creature has turned. */
    const at = async (tick: number, activity?: Activity, ...events: WorldEvent[]) => {
      const e: Entity = { ...angler, ...(activity ? { activity } : {}), creature: { ...angler.creature!, ...(activity?.kind === "fish" ? { heldItem: "tool.rod" } : {}) } };
      const snap = parse("WorldSnapshot", { ...WorldSnapshotFixtures["island-midmorning"], entities: [e], tick, simMillis: tick * 100 });
      v.store.applySnapshot(snap);
      v.store.recentEvents.splice(0, Infinity, ...events);
      v.interp.onSnapshot(snap, tick * 100);
      v.interp.update(tick * 100, 16);
      for (let i = 0; i < 60; i++) {
        v.registry.sync(v.store, v.interp, 1 / 60, 0);
        if (i < 3) await Promise.all([angler.assetId, "item.tool.rod", "item.food.fish", "item.material.reed", "item.material.twig"].map((id) => v.lib.get(id)));
      }
      v.registry.group.updateMatrixWorld(true);
      return v.registry.object(angler.id)!;
    };
    const tackle = () => v.registry.group.getObjectByName("tackle");
    /** The line's middle at both ends, and the float. */
    const drawn = () => {
      const [line, float] = tackle()!.children as [Mesh, Mesh], p = line.geometry.getAttribute("position");
      const point = (i: number) => new Vector3((p.getX(i * 3) + p.getX(i * 3 + 1)) / 2, p.getY(i * 3), (p.getZ(i * 3) + p.getZ(i * 3 + 1)) / 2);
      return { from: point(0), to: point(p.count / 3 - 1), float: float.position.clone() };
    };
    const tip = (root: Object3D) => {
      const { x, y, z } = v.lib.definition("item.tool.rod")!.attachmentPoints.find((a) => a.name === "tip")!.position;
      return root.getObjectByName("rod")!.parent!.localToWorld(new Vector3(x, y, z));
    };
    /** What hangs on the line, if anything is seen there. */
    const hangs = () => {
      const seen: string[] = [];
      tackle()!.traverseVisible((o) => { if (["fish", "reeds", "twigs"].includes(o.name)) seen.push(o.name); });
      return seen;
    };
    return { ...v, at, tackle, drawn, tip, hangs };
  }

  it.each([875, 625])("runs the line from the rod's tip to a float on the real surface, %i mm", async (levelMm) => {
    const b = await bank(levelMm);
    const root = await b.at(100, casts("0001", 0));
    expect(b.registry.creature(angler.id)!.current).toBe("fish");
    const { from, to, float } = b.drawn();
    expect(from.distanceTo(b.tip(root))).toBeLessThan(0.001);
    expect([float.x, float.z]).toEqual([-1.75, -1.75]);
    expect(Math.abs(float.y - levelMm / 1000)).toBeLessThan(0.04);
    expect(Math.hypot(to.x - float.x, to.z - float.z)).toBeLessThan(0.001);
    // The rod points over the water, away from the creature.
    expect(b.tip(root).z).toBeLessThan(0.4);
    expect(b.registry.warnings).toEqual([]);
  });

  it("sits on with the same rod between two casts, and shows only what the world told", async () => {
    const b = await bank();
    const root = await b.at(199, casts("0001", 0));
    const rod = root.getObjectByName("rod")!.parent;
    await b.at(202, undefined, ended("0001", 200));
    expect(root.getObjectByName("rod")!.parent).toBe(rod);
    expect(b.tackle()!.visible).toBe(true);
    expect(b.hangs()).toEqual([]);
    // The next one, and then one with something on it.
    await b.at(204, casts("0002", 203), ended("0001", 200));
    await b.at(404, undefined, ended("0001", 200), ended("0002", 403, "food.fish"));
    expect(b.hangs()).toEqual([]);
    await b.at(415, casts("0003", 405), ended("0002", 403, "food.fish"));
    expect(b.hangs()).toEqual(["fish"]);
    await b.at(470, casts("0003", 405), ended("0002", 403, "food.fish"));
    expect(b.hangs()).toEqual([]);
    expect(root.getObjectByName("rod")!.parent).toBe(rod);
    expect(b.registry.creature(angler.id)!.clipLog.filter((c) => c === "fish")).toHaveLength(1);
    // Nobody fishes on for ever.
    await b.at(700, undefined, ended("0003", 605));
    expect(b.tackle()!.visible).toBe(false);
    expect(root.getObjectByName("rod")).toBeUndefined();
  });

  it("puts everything away at once when a cast ends early, and when the creature goes", async () => {
    const b = await bank();
    const root = await b.at(100, casts("0001", 0));
    expect(b.registry.cast(angler.id)).toBeDefined();
    await b.at(101);
    expect(b.tackle()!.visible).toBe(false);
    expect(b.registry.cast(angler.id)).toBeUndefined();
    expect(root.getObjectByName("rod")).toBeUndefined();
    expect(b.registry.creature(angler.id)!.current).not.toBe("fish");
    // It eats after a catch, and has no line in the air meanwhile.
    await b.at(201, { ...casts("0002", 201), kind: "eat" }, ended("0001", 200, "food.fish"));
    expect(b.tackle()!.visible).toBe(false);

    await b.at(300, casts("0003", 200));
    const freed = vi.fn();
    (b.tackle()!.children[0] as Mesh).geometry.addEventListener("dispose", freed);
    b.store.entities.delete(angler.id);
    b.registry.sync(b.store, b.interp, 1 / 60, 0);
    expect(freed).toHaveBeenCalledTimes(1);
    expect(b.tackle()).toBeUndefined();
  });

  it("looks the same whenever the same moment is drawn", async () => {
    const b = await bank();
    await b.at(9, casts("0001", 0));
    const flies = b.drawn().float;
    expect(flies.y).toBeGreaterThan(1);
    await b.at(150, casts("0001", 0));
    expect(b.drawn().float.y).toBeLessThan(1);
    await b.at(9, casts("0001", 0));
    expect(b.drawn().float.distanceTo(flies)).toBeLessThan(0.05);
  });

  it("draws no line where the world has no water", async () => {
    const b = await bank();
    await b.at(100, { ...casts("0001", 0), targetPosition: { x: 1.25, y: 0.75, z: 1.25 } });
    expect(b.tackle()).toBeUndefined();
  });
});

describe("a campfire", () => {
  const fire: Entity = { ...structuredClone(placed), id: "ent_000090", assetId: "station.campfire", placedItemType: "station.campfire",
    construction: { anchor: { x: 256, y: 16, z: 256 }, footprint: { width: 2, depth: 2 }, rotation: 0, state: "complete", progress: 1 }, transform: { position: { x: 0.5, y: 0, z: 0.5 }, yaw: 0 } };
  const burns = (state?: StationJob["state"]): Entity => {
    const e = structuredClone(fire);
    if (state) e.job = { ...e.job!, state };
    else delete e.job;
    return e;
  };
  const shown = (o: Object3D): boolean => o.visible && (!o.parent || shown(o.parent));

  it("lights only while it burns, and flickers with the world's time alone", async () => {
    const { lib, registry, draw, interp, store } = await viewer();
    draw(burns("running"));
    await lib.get(fire.assetId);
    const at = (simMillis: number, e: Entity) => {
      store.simMillis = simMillis;
      interp.clock.reset();
      interp.onSnapshot(parse("WorldSnapshot", { ...WorldSnapshotFixtures["island-midmorning"], entities: [e], tick: simMillis / 100, simMillis }), 0);
      const root = draw(e, 1);
      return { flames: root.getObjectByName("tongue_1")!.scale.y, lamp: [...registry.lamps()][0]! };
    };
    const first = at(5000, burns("running"));
    expect(shown(first.lamp.anchor)).toBe(true);
    expect(first.lamp.strength).toBeGreaterThan(0.8);
    const strength = first.lamp.strength;
    expect(at(5100, burns("running")).flames).not.toBe(first.flames);
    expect(at(5000, burns("running"))).toMatchObject({ flames: first.flames });
    expect(first.lamp.strength).toBe(strength);
    for (const state of [undefined, "ready"] as const) expect(shown(at(5200, burns(state)).lamp.anchor), state).toBe(false);
    // Flames throw no shadow, and the stones around them do.
    const casts = (name: string) => (registry.object(fire.id)!.getObjectByName(`${name}__geo`) as Mesh).castShadow;
    expect([casts("tongue_1"), casts("ring")]).toEqual([false, true]);
  });

  it("burns behind the door of a stove, with a thin wisp over the pipe that is gone below the ceiling", async () => {
    const stove = (state?: StationJob["state"]): Entity => ({ ...burns(state), assetId: "station.stove", placedItemType: "station.stove" });
    const { lib, registry, draw, interp, store } = await viewer();
    draw(stove("running"));
    await lib.get("station.stove");
    let highest = 0, widest = 0;
    for (let simMillis = 0; simMillis < 20_000; simMillis += 170) {
      store.simMillis = simMillis;
      vi.spyOn(interp, "renderTime", "get").mockReturnValue(simMillis);
      const root = draw(stove("running"), 1);
      root.updateMatrixWorld(true);
      const smoke = root.getObjectByName("smoke") as InstancedMesh, m = new Matrix4(), at = new Vector3(), size = new Vector3();
      for (let i = 0; i < smoke.count; i++) {
        smoke.getMatrixAt(i, m);
        m.premultiply(smoke.matrixWorld).decompose(at, new Quaternion(), size);
        // The mouth of the pipe is two metres up.
        expect(at.y - root.position.y).toBeGreaterThanOrEqual(2);
        highest = Math.max(highest, at.y - root.position.y);
        widest = Math.max(widest, size.x);
      }
    }
    expect(highest).toBeLessThan(2.5);
    expect(widest).toBeLessThan(0.08);
    const root = draw(stove("running"), 1);
    expect(root.getObjectByName("sparks")).toBeUndefined();
    expect([...registry.fires()]).toEqual([{ id: fire.id, closed: true }]);
    // The flames stay in the box behind the bars.
    const flames = new Box3();
    for (const n of [1, 2, 3]) flames.union(new Box3().setFromObject(root.getObjectByName(`tongue_${n}`)!));
    expect((flames.max.z - root.position.z) * 16).toBeLessThan(7);
    expect(shown(draw(stove("ready"), 1).getObjectByName("tongue_1")!)).toBe(false);
    expect([...registry.fires()]).toEqual([]);
    draw(burns("running"));
    await lib.get(fire.assetId);
    draw(burns("running"));
    expect([...registry.fires()]).toEqual([{ id: fire.id, closed: false }]);
  });

  it("has whoever rests near it turn to it while it burns", async () => {
    const { lib, registry, draw, interp } = await viewer();
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    const rest: Activity = { commandId: "cmd_rest0001", kind: "rest", phase: "perform", progress: 0, startedTick: 0 };
    const facing = async (state: StationJob["state"] | undefined, x: number, activity: Activity = rest) => {
      interp.visuals.set(actor.id, { x, y: 0, z: 0.5, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: undefined, activity });
      draw(burns(state));
      draw(actor);
      await Promise.all([lib.get(fire.assetId), lib.get(actor.assetId)]);
      registry.settle();
      for (let i = 0; i < 90; i++) draw(actor);
      const d = registry.object(actor.id)!.children[0]!.getWorldDirection(new Vector3());
      return Math.atan2(d.x, d.z);
    };
    expect(await facing("running", 2.5)).toBeCloseTo(-Math.PI / 2);
    expect(await facing("running", -1.5)).toBeCloseTo(Math.PI / 2);
    expect(await facing("running", 4)).toBeCloseTo(0);
    expect(await facing("ready", 2.5)).toBeCloseTo(0);
    expect(await facing(undefined, 2.5)).toBeCloseTo(0);
    expect(await facing("running", 2.5, { ...rest, kind: "wait" })).toBeCloseTo(0);
  });
});

describe("a desk with a machine", () => {
  const VOXEL = 1 / 16;
  const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
  const deskAt = (rotation: QuarterTurns): Entity => {
    const { job: _, ...rest } = structuredClone(placed);
    const construction = { anchor: { x: 256, y: 16, z: 256 }, footprint: { width: 2, depth: 1 }, rotation, state: "complete", progress: 1 } as const;
    const { x, y, z, yaw } = objectStance(construction, world.blocks.volume);
    return { ...rest, id: "ent_terminal", assetId: "furniture.terminal", placedItemType: "furniture.terminal", affordances: ["inspect", "rest"], construction, transform: { position: { x, y, z }, yaw } };
  };
  const rest: Activity = { commandId: "cmd_rest0001", kind: "rest", phase: "perform", progress: 0, startedTick: 0, targetEntityId: "ent_terminal" };

  async function room(rotation: QuarterTurns = 0) {
    const v = await viewer(), desk = deskAt(rotation);
    /** Frames of a sixtieth of a second, at `seconds` of the world's time. The creature stands beside the desk. */
    const at = (seconds: number, activity: Activity | undefined, frames = 1, lamps = 0) => {
      v.store.simMillis = seconds * 1000;
      v.store.entities.set(desk.id, desk);
      vi.spyOn(v.interp, "renderTime", "get").mockReturnValue(seconds * 1000);
      const { x, y, z } = desk.transform.position;
      v.interp.visuals.set(actor.id, { x: x + 1.1, y, z: z + 0.9, yaw: 0.4, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: undefined, activity });
      for (let i = 0; i < frames; i++) v.draw(actor, lamps);
      v.registry.group.updateMatrixWorld(true);
    };
    at(0, undefined);
    await Promise.all([v.lib.get(desk.assetId), v.lib.get(actor.assetId)]);
    at(0, undefined);
    const model = v.registry.object(desk.id)!, screen = model.getObjectByName("screen_lit")!, stool = model.getObjectByName("stool")!;
    const text = screen.children.find((o) => o instanceof InstancedMesh) as InstancedMesh;
    const lights = () => { let n = 0; v.registry.group.traverse((o) => { if (o.name === "screen_light") n++; }); return n; };
    /** Where a part of the creature is, in the desk's own frame and in voxels. */
    const part = (name: string) => model.worldToLocal(v.registry.object(actor.id)!.getObjectByName(name)!.getWorldPosition(new Vector3())).divideScalar(VOXEL);
    return { ...v, desk, at, model, screen, stool, text, lights, part };
  }

  it("is dark until somebody rests at it, and goes dark when they get up", async () => {
    const r = await room();
    const dark = () => [r.screen.visible, r.lights(), r.stool.position.z];
    expect(dark()).toEqual([false, 0, 0]);
    // On the way there, at rest somewhere else or doing something else to it, the glass stays dark.
    const { targetEntityId: _, ...anywhere } = rest;
    for (const other of [{ ...rest, phase: "approach" }, anywhere, { ...rest, targetEntityId: "ent_000032" }, { ...rest, kind: "inspect" }] as Activity[]) {
      r.at(1, other, 90);
      expect(dark(), other.kind).toEqual([false, 0, 0]);
    }
    const revision = r.registry.shadowRevision;
    r.at(2, rest, 20);
    // The stool comes out first, then the glass comes on.
    expect(r.stool.position.z).toBeGreaterThan(0);
    expect(r.screen.visible).toBe(false);
    expect(r.registry.shadowRevision).toBeGreaterThan(revision);
    r.at(2, rest, 60);
    expect(r.screen.visible).toBe(true);
    expect(r.stool.position.z / VOXEL).toBeCloseTo(12, 6);
    expect(r.lights()).toBeGreaterThan(8);
    r.at(3, undefined, 20);
    expect(r.lights()).toBeGreaterThan(0);
    r.at(3, undefined, 60);
    expect(dark()).toEqual([false, 0, 0]);
  });

  it("is lit at once after a seek, and dark once the creature is gone", async () => {
    const r = await room();
    r.registry.settle();
    r.at(5, rest);
    expect([r.screen.visible, r.stool.position.z / VOXEL]).toEqual([true, 12]);
    r.store.entities.delete(actor.id);
    r.registry.settle();
    r.registry.sync(r.store, r.interp, 1 / 60, 0);
    expect([r.screen.visible, r.stool.position.z, r.lights()]).toEqual([false, 0, 0]);
  });

  it("writes with the world's time alone, and never beside its glass", async () => {
    const r = await room();
    const glass = new Box3().setFromObject(r.screen.parent!).expandByScalar(0.02);
    const written = (seconds: number) => {
      r.at(seconds, rest, 70);
      const box = new Matrix4(), at = new Vector3(), size = new Vector3(), all: number[][] = [];
      for (let i = 0; i < r.text.count; i++) {
        r.text.getMatrixAt(i, box);
        box.premultiply(r.text.matrixWorld).decompose(at, new Quaternion(), size);
        expect(glass.containsBox(new Box3().setFromCenterAndSize(at, size)), `${seconds} s, box ${i}`).toBe(true);
        all.push([...at.toArray(), ...size.toArray()]);
      }
      return all;
    };
    const then = written(21);
    expect(then.length).toBeGreaterThan(3);
    expect(written(21)).toEqual(then);
    for (let s = 28; s < 42; s += 0.7) expect(written(s)).not.toEqual(then);
    expect(written(21)).toEqual(then);
  });

  it.each([0, 1, 2, 3] as const)("has whoever rests there sit before the screen and type, turned %i quarters", async (rotation) => {
    const r = await room(rotation);
    r.registry.settle();
    r.at(1, rest);
    const creature = r.registry.creature(actor.id)!;
    expect(creature.current).toBe("type");
    // The entity stays where the kernel left it.
    const { x, z } = r.desk.transform.position, root = r.registry.object(actor.id)!;
    expect(root.position.x).toBeCloseTo(x + 1.1, 6);
    expect(root.position.z).toBeCloseTo(z + 0.9, 6);
    // Whatever looks at it or hangs over its head goes by where it is seen.
    const seen = r.registry.seenAt(actor.id, new Vector3())!;
    expect(Math.hypot(seen.x - x, seen.z - z) / VOXEL).toBeCloseTo(12, 5);
    expect(seen.y).toBe(root.position.y);
    // Its bottom is on the stool, and its nose in front of the glass and not in it.
    const seat = new Box3().setFromObject(r.stool), hips = r.part("body");
    expect(r.model.worldToLocal(seat.getCenter(new Vector3())).z / VOXEL).toBeCloseTo(12, 1);
    expect(Math.hypot(hips.x, hips.z - 12)).toBeLessThan(0.6);
    expect(hips.y).toBeGreaterThan(6);
    expect(hips.y).toBeLessThan(7);
    const nose = r.part("muzzle");
    expect(Math.abs(nose.x)).toBeLessThan(1.5);
    expect(nose.z).toBeGreaterThan(2);
    expect(nose.z).toBeLessThan(6);
    // Every stroke of the right paw goes down on the board of keys, and comes up again.
    for (const { at } of STROKES.filter((s) => s.paw === "right").slice(0, 6)) {
      r.at(at, rest);
      const down = r.part("grip_r");
      r.at(at + 0.055, rest);
      expect(r.part("grip_r").y, `${at}`).toBeGreaterThan(down.y + 0.5);
      expect(Math.abs(down.x), `${at}`).toBeLessThan(7);
      expect(down.z, `${at}`).toBeGreaterThan(1);
      expect(down.z, `${at}`).toBeLessThan(6);
    }
  });

  it("comes and goes without a jump and without a step", async () => {
    const r = await room();
    const creature = r.registry.creature(actor.id)!, hips = r.registry.object(actor.id)!.getObjectByName("body")!;
    const was = hips.getWorldPosition(new Vector3()), at = new Vector3();
    let step = 0;
    const go = (activity: Activity | undefined, frames: number) => {
      for (let i = 0; i < frames; i++) {
        r.at(1, activity);
        step = Math.max(step, hips.getWorldPosition(at).distanceTo(was));
        was.copy(at);
      }
    };
    go(rest, 90);
    go(undefined, 90);
    expect(step).toBeLessThan(0.06);
    expect(creature.clipLog).toEqual(["idle", "type", "idle"]);
    expect(r.part("body").z / 16).toBeCloseTo(0.9, 1);
    expect(r.registry.seenAt(actor.id, at)!.distanceTo(r.registry.object(actor.id)!.position)).toBeLessThan(1e-6);
  });
});

describe("floating parts", () => {
  it("inspects the pond cell under a lily pad only when that water still belongs to the pond", async () => {
    const { lib, registry, draw } = await viewer();
    const entity = WorldSnapshotFixtures["island-midmorning"]!.entities.find(e => e.assetId === "water.pond.small")!;
    const { ground } = islandBlocks();
    const water = createWater();
    water.apply(ground);
    registry.ground = ground;
    draw(entity);
    await lib.get(entity.assetId);
    const pads = draw(entity).getObjectByName("lily_pads")!;
    registry.group.updateMatrixWorld(true);
    const ray = new Raycaster(new Vector3(18.1, 5, 9.55), new Vector3(0, -1, 0));
    const scene = { ground, water, entities: registry, props: undefined, vegetation: undefined };
    const surface = water.pick(ray)!;
    expect(ray.intersectObject(pads, true)[0]!.distance).toBeLessThan(surface.distance);
    expect(registry.pick(ray)).toBe(entity.id);
    expect(pickVisible(ray, undefined, scene)).toEqual({ x: 292, y: 21, z: 275 });
    expect(pickVisible(ray, undefined, { ...scene, water: undefined })).toBe(entity.id);
    draw({ ...entity, waterBodyId: "wb_lake" });
    expect(pickVisible(ray, undefined, scene)).toBe(entity.id);
    water.dispose();
  });

  it("lily pads follow the pond level", async () => {
    const { lib, registry, draw } = await viewer();
    const entity = WorldSnapshotFixtures["island-midmorning"]!.entities.find((e) => e.assetId === "water.pond.small")!;
    expect(entity.waterBodyId).toBe("wb_pond");
    draw(entity);
    await lib.get(entity.assetId);
    const root = draw(entity);
    const pads = root.getObjectByName("lily_pads")!;
    const base = () => {
      root.updateWorldMatrix(true, true);
      return new Box3().setFromObject(pads).min.y;
    };
    // Without a verified ground the pads keep their authored height, 0.125 m under the pivot.
    expect(base()).toBeCloseTo(entity.transform.position.y - 0.125, 6);
    for (const levelMm of [2625, 2255]) {
      registry.ground = pond(levelMm);
      draw(entity);
      expect(Math.abs(base() - levelMm / 1000), `${levelMm} mm`).toBeLessThan(0.001);
      // The reeds and bank stones stay where they were authored.
      expect(root.getObjectByName("bank_stones")!.position.y).toBe(0);
    }
  });
});

describe("what a creature made", () => {
  const object = (itemType: string, more: Partial<Entity> = {}): Entity => ({
    ...structuredClone(EntityFixtures.bed!), id: "ent_000070", assetId: itemType, placedItemType: itemType, affordances: ["inspect"],
    construction: { anchor: { x: 40, y: 40, z: 40 }, footprint: { width: 2, depth: 1 }, rotation: 0, state: "complete", progress: 1 }, ...more,
  });
  const stands = async (e: Entity) => {
    const v = await viewer();
    const at = objectStance(e.construction!, v.registry.volume);
    const placedAt = (more: Partial<Entity> = {}): Entity => ({ ...e, transform: { position: { x: at.x, y: at.y, z: at.z }, yaw: at.yaw }, ...more });
    v.draw(placedAt());
    await v.lib.get(e.assetId);
    return { ...v, show: (more: Partial<Entity> = {}) => v.draw(placedAt(more)) };
  };

  it("paints the picture on the easel's cloth, and follows a new one", async () => {
    const { show, registry, store, interp } = await stands(object("furniture.easel", { work: { picture: ["rb", "yg"] } }));
    const root = show({ work: { picture: ["rb", "yg"] } });
    const first = root.getObjectByName("picture") as Mesh;
    root.updateMatrixWorld(true);
    // The cloth's middle is 13 voxels up, and its face 2 in front.
    const box = new Box3().setFromObject(first), local = root.worldToLocal(box.getCenter(new Vector3()));
    expect(local.toArray().map((v) => +(v * 16).toFixed(1))).toEqual([0, 13, 2.1]);
    const freed = vi.fn();
    first.geometry.addEventListener("dispose", freed);

    // A snapshot brings the same work as another object. Nothing is drawn again for it.
    const { shadowRevision } = registry;
    show({ work: { picture: ["rb", "yg"] } });
    expect(root.getObjectByName("picture")).toBe(first);
    expect(registry.shadowRevision).toBe(shadowRevision);

    show({ work: { picture: ["w"] } });
    const second = root.getObjectByName("picture") as Mesh;
    expect(second).not.toBe(first);
    expect(freed).toHaveBeenCalledTimes(1);
    const { x, y, z } = root.position;
    root.updateMatrixWorld(true);
    expect(registry.pick(new Raycaster(new Vector3(x, y + 13 / 16, z + 3), new Vector3(0, 0, -1)))).toBe("ent_000070");

    second.geometry.addEventListener("dispose", freed);
    store.entities.delete("ent_000070");
    registry.sync(store, interp, 1 / 60, 0);
    expect(freed).toHaveBeenCalledTimes(2);
  });

  it("puts the carved shape in the place of the rough stone, and the stone back when there is none", async () => {
    const { show } = await stands(object("furniture.carving"));
    const rough = () => show().getObjectByName("rough")!.visible;
    expect(rough()).toBe(true);
    const root = show({ work: { shape: [["ss", "ss"]] } });
    expect(root.getObjectByName("rough")!.visible).toBe(false);
    expect(root.getObjectByName("plinth")!.visible).toBe(true);
    root.updateMatrixWorld(true);
    const box = new Box3().setFromObject(root.getObjectByName("shape")!);
    expect(box.min.y - root.position.y).toBeCloseTo(3 / 16);
    expect(rough()).toBe(true);
    expect(root.getObjectByName("shape")).toBeUndefined();
  });

  it("raises the letter box's flag while a letter waits, and lays it down again", async () => {
    const box = object("furniture.letter_box", { id: "ent_letterbox", construction: { anchor: { x: 40, y: 40, z: 40 }, footprint: { width: 1, depth: 1 }, rotation: 2, state: "complete", progress: 1 } });
    const { registry, show } = await stands(box);
    const top = () => {
      const root = show();
      root.updateMatrixWorld(true);
      return (new Box3().setFromObject(root.getObjectByName("flag")!).max.y - root.position.y) * 16;
    };
    // Down, it lies along the box, under its roof.
    expect(top()).toBeLessThan(16);
    registry.letterWaits = true;
    const rising = top();
    expect(rising).toBeLessThan(20);
    for (let i = 0; i < 60; i++) show();
    expect(top()).toBeCloseTo(21);
    const { shadowRevision } = registry;
    show();
    expect(registry.shadowRevision).toBe(shadowRevision);
    registry.letterWaits = false;
    for (let i = 0; i < 60; i++) show();
    expect(top()).toBeLessThan(16);
  });

  it("paints a flag's own cloth, and opens a book that is written in", async () => {
    const flag = await stands(object("furniture.flag"));
    const root = flag.show(), cloth = root.getObjectByName("flag") as Mesh, bare = cloth.geometry;
    const freed = vi.fn();
    bare.addEventListener("dispose", freed);
    flag.show({ work: { picture: ["rb"] } });
    expect(root.getObjectByName("flag")).toBe(cloth);
    expect(cloth.geometry).not.toBe(bare);
    expect(freed).toHaveBeenCalledTimes(1);
    expect(root.getObjectByName("picture")).toBeUndefined();
    root.updateMatrixWorld(true);
    // One can still click it, and the stiff cloth of the model is out of the way.
    const { x, y, z } = root.position;
    expect(flag.registry.pick(new Raycaster(new Vector3(x + 1 / 16, y + 23 / 16, z + 3), new Vector3(0, 0, -1)))).toBe("ent_000070");
    expect(root.getObjectByName("cloth__geo")!.visible).toBe(false);

    const book = await stands(object("furniture.book", { construction: { anchor: { x: 40, y: 40, z: 40 }, footprint: { width: 1, depth: 1 }, rotation: 0, state: "complete", progress: 1 } }));
    const shown = (more: Partial<Entity> = {}) => ["shut", "open"].map((part) => book.show(more).getObjectByName(part)!.visible);
    expect(shown()).toEqual([true, false]);
    expect(shown({ work: { pages: ["Rain again."] } })).toEqual([false, true]);
    expect(shown()).toEqual([true, false]);
  });

  it("opens the chest that it is at, and shuts it again", async () => {
    const { lib, registry, store, draw, interp } = await viewer();
    const chest = object("furniture.chest", { inventory: { capacity: 24, items: [{ itemType: "block.plank", quantity: 3 }] } });
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    const pose = { ...actor.transform.position, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: undefined };
    const activity: Entity["activity"] = { commandId: "cmd_take0001", kind: "take_out", phase: "perform", progress: 0, startedTick: 0, targetEntityId: chest.id };
    store.entities.set(chest.id, chest);
    interp.visuals.set(actor.id, { ...pose, activity: undefined });
    draw(actor);
    await Promise.all([lib.get(chest.assetId), lib.get(actor.assetId)]);
    draw(actor);
    const root = registry.object(chest.id)!, lid = root.getObjectByName("lid")!, contents = root.getObjectByName("contents")!;
    expect(lid.rotation.x).toBeCloseTo(0);
    expect(contents.visible).toBe(false);
    interp.visuals.set(actor.id, { ...pose, activity });
    for (let i = 0; i < 40; i++) draw(actor);
    expect(lid.rotation.x).toBeLessThan(-1);
    expect(contents.visible).toBe(true);
    interp.visuals.set(actor.id, { ...pose, activity: undefined });
    for (let i = 0; i < 120; i++) draw(actor);
    expect(lid.rotation.x).toBeCloseTo(0);
  });

  it("looks for a moment at a find that it picked up, and not at a chest", async () => {
    for (const [item, found] of [["curio.shell", true], ["curio.feather", true], ["furniture.chest", false]] as const) {
      const { lib, registry, store, draw, interp } = await viewer();
      const thing = object(item, { construction: { anchor: { x: 40, y: 40, z: 40 }, footprint: lib.definition(item)!.footprint, rotation: 0, state: "complete", progress: 1 } });
      const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
      const pose = { ...actor.transform.position, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: undefined };
      const activity: Entity["activity"] = { commandId: "cmd_pick0001", kind: "pick_up", phase: "perform", progress: 0, startedTick: 0, targetEntityId: thing.id };
      store.entities.set(thing.id, thing);
      interp.visuals.set(actor.id, { ...pose, activity });
      draw(actor);
      await Promise.all([lib.get(item), lib.get(actor.assetId)]);
      draw(actor);
      store.entities.delete(thing.id);
      interp.visuals.set(actor.id, { ...pose, activity: undefined });
      draw(actor);
      await Promise.resolve();
      const root = draw(actor), paw = root.getObjectByName("grip_r")!;
      expect(paw.children.length > 0, item).toBe(found);
      expect(registry.creature(actor.id)!.current === "inspect", item).toBe(found);
      expect(registry.object(thing.id)).toBeUndefined();
      vi.spyOn(interp, "renderTime", "get").mockReturnValue((store.simMillis += 5000));
      draw(actor);
      expect(paw.children, item).toHaveLength(0);
    }
  });

  it("beats the drum before its belly", async () => {
    const { lib, registry, draw, interp } = await viewer();
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    const activity: Entity["activity"] = { commandId: "cmd_play0002", kind: "play", phase: "perform", progress: 0, startedTick: 0, tune: { eighthMillis: 250, notes: [{ pitch: 60, eighths: 8 }] } };
    interp.visuals.set(actor.id, { ...actor.transform.position, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: "tool.drum", activity });
    draw(actor);
    await Promise.all([lib.get(actor.assetId), lib.get("item.tool.drum")]);
    for (let i = 0; i < 90; i++) {
      draw(actor);
      await Promise.resolve();
    }
    const root = draw(actor);
    expect(registry.creature(actor.id)!.current).toBe("drum");
    const drum = root.getObjectByName("drum")!;
    expect(root.getObjectByName("body")!.getObjectByName("drum")).toBe(drum);
    root.updateMatrixWorld(true);
    // The tune's first beat is now: the right paw is on the skin, and the left one waits over it.
    const skin = registry.instrumentEnd(actor.id, new Vector3())!, box = (arm: string) => new Box3().setFromObject(root.getObjectByName(arm)!);
    expect(box("arm_r").distanceToPoint(skin)).toBeLessThan(0.06);
    expect(box("arm_l").min.y).toBeGreaterThan(box("arm_r").min.y + 0.05);
    // It hangs over the ground.
    expect(new Box3().setFromObject(drum).min.y - root.position.y).toBeGreaterThan(0);
  });

  it("holds the flute to its mouth while it plays, and in its paw otherwise", async () => {
    const { lib, registry, draw, interp } = await viewer();
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    actor.creature!.heldItem = "tool.flute";
    const activity: Entity["activity"] = { commandId: "cmd_play0001", kind: "play", phase: "perform", progress: 0, startedTick: 0, tune: { eighthMillis: 250, notes: [{ pitch: 72, eighths: 8 }] } };
    const pose = { ...actor.transform.position, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, heldItem: "tool.flute" };
    interp.visuals.set(actor.id, { ...pose, activity });
    draw(actor);
    await Promise.all([lib.get(actor.assetId), lib.get("item.tool.flute")]);
    for (let i = 0; i < 90; i++) {
      draw(actor);
      await Promise.resolve();
    }
    const root = draw(actor);
    expect(registry.creature(actor.id)!.current).toBe("play");
    const flute = root.getObjectByName("flute")!;
    expect(root.getObjectByName("muzzle")!.getObjectByName("flute")).toBe(flute);
    root.updateMatrixWorld(true);
    // It passes in front of both paws, and reaches past the right one.
    const box = new Box3().setFromObject(flute), size = box.getSize(new Vector3());
    expect(size.x).toBeGreaterThan(3 * size.y);
    const paw = root.getObjectByName("grip_r")!.getWorldPosition(new Vector3());
    expect(box.min.x).toBeLessThan(paw.x - 0.05);
    expect(paw.distanceTo(box.clampPoint(paw, new Vector3()))).toBeLessThan(0.16);
    expect(registry.instrumentEnd(actor.id, new Vector3())!.x).toBeCloseTo(box.min.x, 1);

    interp.visuals.set(actor.id, { ...pose, activity: undefined });
    draw(actor);
    await Promise.resolve();
    expect(root.getObjectByName("grip_r")!.getObjectByName("flute")).toBeDefined();
    expect(root.getObjectByName("muzzle")!.getObjectByName("flute")).toBeUndefined();
  });
});

describe("a little boat", () => {
  const { assetId, label, orders } = world.finds!.trade!;
  const { words, wants, gives } = orders[0]!;
  const boat: Entity = { id: "ent_boat", kind: "structure", assetId, label, trade: { words, wants, gives },
    transform: { position: { x: -107.5, y: 0.5, z: 39.25 }, yaw: 0 } };

  async function shore() {
    const v = await viewer();
    const ink = { fillText: vi.fn(), fillRect: vi.fn(), measureText: () => ({ width: 48 }) };
    vi.stubGlobal("document", { createElement: () => ({ getContext: () => ink }) });
    const clock = vi.spyOn(v.interp, "renderTime", "get");
    function show(at: number, there: boolean) {
      clock.mockReturnValue(at);
      v.store.simMillis = at;
      if (there) v.store.entities.set(boat.id, boat);
      else v.store.entities.delete(boat.id);
      v.registry.sync(v.store, v.interp, 1 / 60, 0);
      return v.registry.object(boat.id);
    }
    await v.lib.get(assetId);
    return { ...v, show, ink };
  }

  it("glides in from the stern without moving the entity, puts the order on the board, and leaves picking immediately", async () => {
    const { registry, show, store, ink } = await shore();
    store.entities.set(placed.id, placed);
    show(0, false);
    const pivot = show(1000, true)!;
    await Promise.resolve();
    show(2000, true);
    const hull = pivot.children[0]!;
    expect(ink.fillText).toHaveBeenCalled();
    expect(hull.getObjectByName("words")).toBeDefined();
    expect(hull.position.x).toBeLessThan(-3);
    expect(Math.abs(hull.rotation.x)).toBeGreaterThan(0.01);
    expect(pivot.position.toArray()).toEqual([-107.5, 0.5, 39.25]);
    expect(store.entities.get(boat.id)!.transform.position.x).toBe(-107.5);
    show(6000, true);
    expect(hull.position.length()).toBe(0);
    expect(show(6500, false)).toBeUndefined();
    expect(pivot.userData.entityId).toBeUndefined();
    show(8500, false);
    expect(hull.position.x).toBeLessThan(-1);
    expect(pivot.parent).toBe(registry.group);
    show(11_000, false);
    expect(pivot.parent).toBeNull();
  });

  it("comes straight to rest on a first snapshot or seek and never replays a departure", async () => {
    const { registry, show } = await shore();
    const pivot = show(2000, true)!;
    await Promise.resolve();
    show(2500, true);
    expect(pivot.children[0]!.position.length()).toBe(0);
    show(3000, false);
    registry.settle();
    expect(pivot.parent).toBeNull();
    const here = show(8000, true)!;
    await Promise.resolve();
    show(8300, true);
    expect(here.children[0]!.position.length()).toBe(0);
    registry.settle();
    show(9000, false);
    expect(here.parent).toBeNull();
  });
});

it("lets a placed kite ride the wind, with its tail hanging still in a calm", async () => {
  const { lib, store, draw, interp } = await viewer();
  const assetId = "furniture.kite";
  const e: Entity = { id: "ent_kite", kind: "prop", assetId, placedItemType: assetId, transform: placed.transform };
  const root = draw(e);
  await lib.get(assetId);
  const look = (t: number, speed: number) => {
    vi.spyOn(interp, "renderTime", "get").mockReturnValue(t);
    store.simMillis = t;
    store.environment = { variables: [{ variable: "wind_speed", value: speed }] } as unknown as typeof store.environment;
    draw(e);
    return ["swing_1", "swing_2"].map((name) => root.getObjectByName(name)!.rotation.x);
  };
  const calm = look(120, 0);
  expect(look(670, 0)).toEqual(calm);
  expect(calm[0]! + calm[1]!).toBeCloseTo(0);
  expect(look(120, 8)).not.toEqual(look(670, 8));
  expect(look(120, 8)).not.toEqual(calm);
});
