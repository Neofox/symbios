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

const { worldId, spatial, placement } = parse("WorldManifest", islandManifest);
const seed = islandEntities.entities.map((entity) => parse("Entity", entity));

it("uses the approved island extent and construction limits in the runtime and fixtures", () => {
  expect(spatial).toMatchObject({
    origin: { x: -128, y: 0, z: -128 }, cellSizeMeters: 1, gridWidth: 256, gridDepth: 256,
  });
  expect(placement).toEqual({ min: { x: 8, z: 8 }, max: { x: 247, z: 247 }, maxHeightMeters: 24 });
  expect(WorldManifestFixtures.island).toMatchObject({ spatial, placement });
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
      x: spatial.origin.x + (anchor.x + width / 2) * spatial.cellSizeMeters,
      z: spatial.origin.z + (anchor.z + depth / 2) * spatial.cellSizeMeters,
    });
  }
});

it("keeps the cabin at its home plot across startup, recordings and known places", () => {
  const cabin = EntityFixtures["cabin-rotated"]!;
  const home = { x: -10, y: 1, z: 10.5 };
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
