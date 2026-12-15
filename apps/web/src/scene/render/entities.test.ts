import { readFile } from "node:fs/promises";
import { parse, type Entity } from "@symbios/contracts";
import { EntityFixtures } from "@symbios/contracts/fixtures";
import { PointLight, Raycaster, Vector3 } from "three";
import { afterEach, describe, expect, it, vi } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { PoseInterpolator } from "../stream/interpolation.ts";
import { WorldStore } from "../stream/world-store.ts";
import { AssetLibrary } from "./assets.ts";
import { EntityRegistry, stationVariant } from "./entities.ts";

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
  return { lib, delay, registry, draw, interp };
}

describe("authoritative workshop models", () => {
  it("uses only the job, never the deadline, to select a variant", () => {
    expect(stationVariant(placed)).toBe("ready");
    expect(stationVariant({ ...placed, job: { ...placed.job!, state: "running" } })).toBe("working");
    expect(stationVariant(EntityFixtures["cabin-rotated"]!)).toBe("idle");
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

  it.each(["material.torch", "material.candle"])("keeps the placed %s lamp on under the roof by day", async assetId => {
    const { lib, draw } = await viewer();
    const e: Entity = { ...placed, assetId, placedItemType: assetId,
      construction: { ...placed.construction!, footprint: { width: 1, depth: 1 } },
      transform: { position: { x: 0.25, y: 1, z: 2.25 }, yaw: 0 } };
    delete e.job;
    const root = draw(e);
    await lib.get(assetId);
    const light = root.getObjectByName("flame_point") as PointLight;
    expect(light).toBeInstanceOf(PointLight);
    expect(light.visible).toBe(true);
    const intensity = light.intensity;
    expect(intensity).toBeGreaterThan(0);
    draw(e, 1);
    expect(light.intensity).toBe(intensity);
    draw({ ...e, placedItemType: "decoration" }, 0);
    expect(light.visible).toBe(false);
  });

  it("turns the working model toward the sampled target without moving the entity", async () => {
    const { lib, registry, draw, interp } = await viewer();
    const actor = structuredClone(EntityFixtures["creature-with-inventory"]!);
    const root = draw(actor);
    await lib.get(actor.assetId);
    const activity = { commandId: "cmd_dig00001", startedTick: 1, kind: "dig", phase: "perform", progress: 0.5,
      targetPosition: { x: 1.5, y: 0.75, z: 2.5 } } as const;
    const pose = { ...actor.transform.position, yaw: 0, speed: 0, visualSpeed: 0, catchingUp: false, activity };
    interp.visuals.set(actor.id, pose);
    for (let i = 0; i < 30; i++) draw(actor);
    expect(root.rotation.y).toBe(0);
    expect(registry.creature(actor.id)!.root.rotation.y).toBeCloseTo(Math.PI / 2, 2);
    interp.visuals.set(actor.id, { ...pose, activity: undefined });
    for (let i = 0; i < 30; i++) draw(actor);
    expect(registry.creature(actor.id)!.root.rotation.y).toBeCloseTo(0, 2);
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
