import { parse, type Entity, type PublicPlant } from "@symbios/contracts";
import { expect, it } from "vitest";
import island from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { islandBlocks } from "../fixtures/island-export.ts";
import { HIVE } from "../render/bees.ts";
import { sceneryBlocks } from "./scenery.ts";

const world = parse("WorldManifest", island);
const { store } = islandBlocks();
const prop = (asset: string) => store.props.find(p => p.assetId === asset)!;
const nothing = { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [] };

it("identifies each exported prop and distinguishes living flora from finite salvage", () => {
  for (const p of store.props) {
    const blocks = sceneryBlocks(p.id, world, store)!;
    expect(blocks[0]!.html, p.assetId).not.toContain(p.id);
    expect(blocks[1]!.html).toContain(p.id);
    expect(blocks[0]!.html.includes("Dismantling")).toBe(!store.plant(p.id));
  }
  expect(sceneryBlocks(prop("prop.standing_stone.fallen").id, world, store)![0]!.html).toContain("Fallen standing stone");
  expect(sceneryBlocks(prop("prop.lantern_post").id, world, store)![0]!.html).toContain("1 plank and 1 lantern");
});

it("follows the overlay through a last gather and dismantling without holding a stale card", () => {
  const id = prop("prop.shipwreck").id;
  const before = sceneryBlocks(id, world, store)![0]!.html;
  for (const words of ["Shipwreck", "Gathering", "Sea chest", "1 of 1 left", "Dismantling", "6 planks", "Ungathered supplies"]) expect(before).toContain(words);
  const empty = store.applyChange({ ...nothing, scenery: [{ id, cleared: false, gathersLeft: 0 }] }, 1).store;
  const after = sceneryBlocks(id, world, empty)![0]!.html;
  expect(after).toContain("Depleted");
  expect(after).toContain("6 planks");
  expect(after).not.toContain("Ungathered supplies");
  const gone = empty.applyChange({ ...nothing, scenery: [{ id, cleared: true }] }, 2).store;
  expect(sceneryBlocks(id, world, gone)).toBeUndefined();
});

it("keeps the hive and timber distinct, including when the winter tree has no honeycomb", () => {
  const id = prop(HIVE).id;
  const tree = store.plant(id)!;
  const summer = sceneryBlocks(id, world, store)![0]!.html;
  for (const words of ["Beehive tree", "Mature", "Honeycomb", "Felling", "Bark", "Log"]) expect(summer).toContain(words);
  const dormant: PublicPlant = { ...tree, bare: true, products: tree.products.map(p => p.itemType === "food.honeycomb" ? { ...p, fill: "empty" } : p) };
  const winter = store.applyChange({ ...nothing, scenery: [], plants: { upserts: [dormant], removed: [] } }, 1).store;
  const card = sceneryBlocks(id, world, winter)![0]!.html;
  for (const words of ["leafless", "hive is quiet", "Empty", "Felling"]) expect(card).toContain(words);
  const gone = winter.applyChange({ ...nothing, scenery: [{ id, cleared: true }], plants: { upserts: [], removed: [id] } }, 2).store;
  expect(sceneryBlocks(id, world, gone)).toBeUndefined();
});

it("respects named plants, required tools, and shared structural stock on wild shrubs", () => {
  const oak = store.plants.find(p => p.ownerId.startsWith("ent_") && p.species === "flora.oak")!;
  const entity: Entity = { id: oak.ownerId, kind: "flora", assetId: oak.assetId, label: "old oak", affordances: ["inspect", "gather"],
    transform: { position: { x: 0, y: 0, z: 0 }, yaw: 0 } };
  const named = { ...oak, products: [...oak.products.filter(p => p.itemType !== "block.log"), { itemType: "block.log", fill: "full" as const }] };
  const view = (p: PublicPlant) => ({ props: [], visibleProp: () => false, plant: () => p });
  const words = sceneryBlocks(oak.ownerId, world, view(named), entity)![0]!.html;
  expect(words).toContain("Old oak");
  expect(words).toContain("needs a knife");
  expect(words).not.toContain("Felling");
  const shrub = store.plants.find(p => p.species === "flora.shrub" && p.stage === "mature")!;
  const reeds = sceneryBlocks(shrub.ownerId, world, view({ ...shrub, products: [{ itemType: "material.reed", fill: "partial" }] }))![0]!.html;
  expect(reeds).toContain("Shared stock");
  expect(reeds).toContain("Clearing");
});
