import { expect, it } from "vitest";
import islandEntities from "../../../worlds/island/entities.json" with { type: "json" };
import islandManifest from "../../../worlds/island/manifest.json" with { type: "json" };
import {
  DecisionRequestFixtures,
  EntityFixtures,
  ObservationFixtures,
  streamFixtures,
  WorldManifestFixtures,
  WorldSnapshotFixtures,
} from "../src/generated/fixtures.ts";
import { parse } from "../src/validate.ts";

const { worldId, blocks, placement } = parse("WorldManifest", islandManifest);
const seed = islandEntities.entities.map((entity) => parse("Entity", entity));

it("uses the approved island extent and construction limits in the runtime and fixtures", () => {
  const { size } = blocks.volume;
  expect(placement).toEqual({ min: { x: 16, y: 1, z: 16 }, max: { x: 495, y: 63, z: 495 } });
  for (const axis of ["x", "y", "z"] as const) {
    expect(placement.min[axis]).toBeGreaterThanOrEqual(0);
    expect(placement.max[axis]).toBeLessThan(size[axis]);
    expect(placement.min[axis]).toBeLessThanOrEqual(placement.max[axis]);
  }
  expect(WorldManifestFixtures.island).toMatchObject({ blocks, placement });
});

const snapshots = [
  ...Object.values(WorldSnapshotFixtures),
  ...Object.values(streamFixtures).flat().flatMap((msg) => msg.type === "snapshot" ? [msg.snapshot] : []),
].filter((snapshot) => snapshot.worldId === worldId);

it("places constructed entities at the centre of their rotated footprint in world metres", () => {
  const entities = [...seed, ...Object.values(EntityFixtures), ...snapshots.flatMap((s) => s.entities)];
  for (const { id, construction, transform } of entities) {
    if (!construction) continue;
    const { footprint, rotation, anchor } = construction;
    const width = rotation % 2 ? footprint.depth : footprint.width;
    const depth = rotation % 2 ? footprint.width : footprint.depth;
    expect(transform.position, id).toMatchObject({
      x: blocks.volume.origin.x + (anchor.x + width / 2) * blocks.volume.blockMeters,
      y: blocks.volume.origin.y + anchor.y * blocks.volume.blockMeters,
      z: blocks.volume.origin.z + (anchor.z + depth / 2) * blocks.volume.blockMeters,
    });
  }
});

it("keeps the cottage's bed at its place across startup, recordings and known places", () => {
  // The bed (plan 6) stands on the cottage's plank floor, which tops out at 7 m.
  const bed = seed.find((entity) => entity.id === "ent_000036")!;
  const home = { x: -9, y: 7, z: 11.75 };
  expect(bed.placedItemType).toBe("furniture.bed");
  expect(bed.transform.position).toEqual(home);
  const observations = [
    ...Object.values(ObservationFixtures),
    ...Object.values(DecisionRequestFixtures).map((r) => r.observation),
  ];
  const fixtures = Object.values(EntityFixtures).filter((e) => e.id === bed.id);
  const recorded = snapshots.flatMap((s) => s.entities.filter((e) => e.id === bed.id));
  const places = observations.filter((o) => o.worldId === worldId).flatMap((o) => o.knownPlaces.filter((p) => p.entityId === bed.id));
  // Each check below must compare something: the Entity fixture, the island snapshots and the
  // mind's known places all hold the bed.
  expect({ fixtures: fixtures.length > 0, recorded: recorded.length > 0, places: places.length > 0 }).toEqual({ fixtures: true, recorded: true, places: true });
  for (const entity of [...fixtures, ...recorded]) expect(entity.transform.position).toEqual(home);
  for (const place of places) expect(place.position).toEqual(home);
});
