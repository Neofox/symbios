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

it("keeps the cabin at its home plot across startup, recordings and known places", () => {
  const cabin = EntityFixtures["cabin-rotated"]!;
  const home = { x: -10, y: 6.5, z: 10.5 };
  expect(cabin.transform.position).toEqual(home);
  expect(seed.find((entity) => entity.id === cabin.id)?.transform.position).toEqual(home);
  for (const snapshot of snapshots) {
    for (const entity of snapshot.entities.filter((e) => e.id === cabin.id)) {
      expect(entity.transform.position).toEqual(home);
    }
  }
  const observations = [
    ...Object.values(ObservationFixtures),
    ...Object.values(DecisionRequestFixtures).map((r) => r.observation),
  ];
  for (const observation of observations.filter((o) => o.worldId === worldId)) {
    for (const place of observation.knownPlaces.filter((p) => p.entityId === cabin.id)) {
      expect(place.position).toEqual(home);
    }
  }
});
