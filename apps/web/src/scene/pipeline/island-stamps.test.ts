// The island's stamps (plan 6): each converted prop becomes a block template inside its old
// footprint, the cottage stands on the cabin's, and nothing the island opens with stands in a
// stamped cell or a placed object's box.
import { parse, type BlockWorld } from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { describe, expect, it } from "vitest";
import catalogFile from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import manifestFile from "../../../../../worlds/island/manifest.json" with { type: "json" };
import seed from "../../../../../worlds/island/entities.json" with { type: "json" };
import island from "../../../../../assets/source/terrain/island.terrain.ts";
import { stampCells, stampObjects, type Stamp } from "../../../../../assets/source/terrain/templates/template.ts";
import { islandStamps, stampBox } from "./island-stamps.ts";

const repo = new URL("../../../../../", import.meta.url);
const decode = (gz: Buffer) => parse("BlockWorld", JSON.parse(gunzipSync(gz).toString("utf8"))) as BlockWorld;

const manifest = parse("WorldManifest", manifestFile);
const catalog = parse("AssetManifest", catalogFile);
const { origin, blockMeters: bm } = manifest.blocks.volume;
const t = island.build();
const stamps = islandStamps(t);

// Each converted prop's template and its old footprint (width × depth at quarter turn 0) and
// height above its pivot's layer, as the asset catalog gave them before plan 6 deleted the props.
const CONVERTED: Record<string, { template: string; w: number; d: number; h: number }> = {
  "prop.ruin_wall": { template: "ruin_wall", w: 6, d: 2, h: 4 },
  "prop.watchtower_ruin": { template: "watchtower", w: 10, d: 10, h: 14 },
  "prop.ruined_arch": { template: "ruined_arch", w: 12, d: 4, h: 10 },
  "prop.stone_altar": { template: "stone_altar", w: 4, d: 2, h: 2 },
  "prop.boulder": { template: "boulder", w: 2, d: 2, h: 2 },
  "prop.sea_stack": { template: "sea_stack", w: 6, d: 6, h: 16 },
};

/**
 * The 40 converted props as the island's export placed them before plan 6 (at 4d231fe): asset, pivot in world
 * metres and quarter turn. Literals, because a checkout need not hold that commit.
 */
const OLD_PROPS: readonly (readonly [assetId: string, x: number, y: number, z: number, rotation: number])[] = [
  ["prop.ruin_wall", -58.5, 10.5, -67.5, 1],
  ["prop.ruin_wall", -48.5, 14, -71.5, 1],
  ["prop.ruin_wall", -54.5, 10, -60.5, 0],
  ["prop.ruin_wall", -14.5, 7.5, -48.5, 0],
  ["prop.ruin_wall", 25.5, 6.5, -69.5, 1],
  ["prop.ruin_wall", -36.5, 9, -40.5, 0],
  ["prop.watchtower_ruin", -51.5, 14, -68.5, 0],
  ["prop.ruined_arch", 97, 4.5, 67, 1],
  ["prop.stone_altar", 81, 6, -6.5, 0],
  ["prop.sea_stack", 109.5, -1, 63.5, 0],
  ["prop.sea_stack", 115.5, -1, 74.5, 1],
  ["prop.sea_stack", 103.5, -1, 82.5, 2],
  ["prop.boulder", -39.6875, 6, -108.3125, 3],
  ["prop.boulder", -27.5, 9.5, -107.4375, 3],
  ["prop.boulder", 16.3125, 15.5, -103.4375, 3],
  ["prop.boulder", -32.5625, 15.5, -101.4375, 2],
  ["prop.boulder", 10.6875, 17, -98.3125, 2],
  ["prop.boulder", -36.625, 15.5, -97.6875, 3],
  ["prop.boulder", 29.6875, 21.5, -96.75, 3],
  ["prop.boulder", -30.4375, 20, -94.6875, 1],
  ["prop.boulder", 30.5, 21.5, -92.5, 2],
  ["prop.boulder", -68.5625, 18.5, -91.5, 2],
  ["prop.boulder", -3.375, 21.5, -90.75, 1],
  ["prop.boulder", -58.4375, 21.5, -89.75, 2],
  ["prop.boulder", 5.625, 21.5, -89.5625, 1],
  ["prop.boulder", -46.3125, 20, -86.4375, 0],
  ["prop.boulder", -69.6875, 21.5, -85.75, 0],
  ["prop.boulder", 40.3125, 15.5, -84.5625, 3],
  ["prop.boulder", -55.3125, 23, -83.6875, 0],
  ["prop.boulder", -36.5625, 20, -83.25, 0],
  ["prop.boulder", -64.4375, 23, -81.5625, 2],
  ["prop.boulder", -61.5625, 21.5, -81.4375, 1],
  ["prop.boulder", 8.25, 17, -80.4375, 1],
  ["prop.boulder", -76.3125, 17, -78.4375, 0],
  ["prop.boulder", -68.25, 18.5, -78.4375, 0],
  ["prop.boulder", -81.5, 18.5, -77.25, 2],
  ["prop.boulder", -69.3125, 15.5, -75.3125, 0],
  ["prop.boulder", -15.375, 7, -65.3125, 1],
  ["prop.boulder", 75.3125, 5, -24.75, 0],
  ["prop.boulder", 95.375, 5, 58.4375, 3],
];
/** The cabin's anchor block and its footprint at 4d231fe. */
const OLD_CABIN = { anchor: { x: 232, y: 29, z: 272 }, footprint: { width: 8, depth: 10 } };

interface Box {
  x0: number;
  y0: number;
  z0: number;
  x1: number;
  y1: number;
  z1: number;
}

/** The kernel's assetBox for a pivot: the turned footprint centred on (x, z), from the pivot's layer up. */
function pivotBox(x: number, y: number, z: number, rotation: number, w: number, d: number, h: number): Box {
  const [fw, fd] = rotation % 2 ? [d, w] : [w, d];
  const x0 = Math.floor((x - origin.x) / bm - fw / 2 + 0.5);
  const z0 = Math.floor((z - origin.z) / bm - fd / 2 + 0.5);
  const y0 = (y - origin.y) / bm;
  return { x0, y0, z0, x1: x0 + fw - 1, y1: y0 + h - 1, z1: z0 + fd - 1 };
}

const inside = (b: Box, x: number, y: number, z: number) => x >= b.x0 && x <= b.x1 && y >= b.y0 && y <= b.y1 && z >= b.z0 && z <= b.z1;

describe("island stamps", () => {
  it("stamps every converted prop inside its old footprint", () => {
    expect(OLD_PROPS).toHaveLength(40);
    const unmatched = new Set(stamps.filter(s => s.template.id !== "cottage"));
    expect(unmatched.size).toBe(40);
    for (const [assetId, x, y, z, rotation] of OLD_PROPS) {
      const c = CONVERTED[assetId]!;
      const old = `${assetId} at ${x},${y},${z}`;
      const box = pivotBox(x, y, z, rotation, c.w, c.d, c.h);
      // The stamp of a prop is anchored at its old box's minimum corner, on its layer, turned as it was.
      const mine = [...unmatched].filter(s => s.template.id === c.template && s.anchor.x === box.x0 && s.anchor.y === box.y0 && s.anchor.z === box.z0 && s.rotation === rotation);
      expect(mine, old).toHaveLength(1);
      const s = mine[0]!;
      unmatched.delete(s);
      expect(s.template.size, old).toEqual({ w: c.w, h: c.h, d: c.d });
      for (const cell of stampCells(s)) expect(inside(box, cell.x, cell.y, cell.z), `${old}, cell ${cell.x},${cell.y},${cell.z}`).toBe(true);
      expect(s.template.objects, old).toEqual([]);
      // Its whole stamped box, foundation included, stays in the footprint's columns.
      const b = stampBox(s);
      expect([b.min.x >= box.x0, b.max.x <= box.x1, b.min.z >= box.z0, b.max.z <= box.z1, b.max.y <= box.y1], old).toEqual([true, true, true, true, true]);
    }
    expect(unmatched.size).toBe(0);
  });

  it("stamps the cottage on the cabin's footprint at quarter turn 0", () => {
    const cottages = stamps.filter(s => s.template.id === "cottage");
    expect(cottages).toHaveLength(1);
    const s = cottages[0]!;
    // Turned 0, so the door in its −Z wall faces spawn, as the cabin's turned front did.
    expect(s.rotation).toBe(0);
    expect(s.anchor).toEqual(OLD_CABIN.anchor);
    const { width, depth } = OLD_CABIN.footprint;
    const b = stampBox(s);
    // The box is taken from the cells: the roof overhangs the footprint by one block on every side.
    expect(b).toEqual({ min: { x: s.anchor.x - 1, y: 0, z: s.anchor.z - 1 }, max: { x: s.anchor.x + width, y: s.anchor.y + 14, z: s.anchor.z + depth } });
    const door = stampObjects(s).find(o => o.itemType === "furniture.door")!;
    expect(door.z).toBe(s.anchor.z);
  });

  it("no opening plant or prop intersects a template cell or object box", () => {
    const world = decode(readFileSync(new URL("assets/runtime/world/island.blocks.json.gz", repo)));
    const assets = new Map(catalog.assets.map(a => [a.assetId, a]));
    const objects = new Map(manifest.workshop.objects.map(o => [o.itemType, o]));
    const taken = new Map<string, string>();
    const take = (b: Box, what: string) => {
      for (let y = b.y0; y <= b.y1; y++) for (let z = b.z0; z <= b.z1; z++) for (let x = b.x0; x <= b.x1; x++) taken.set(`${x},${y},${z}`, what);
    };
    for (const s of stamps as Stamp[]) {
      for (const c of stampCells(s)) take({ x0: c.x, y0: c.y, z0: c.z, x1: c.x, y1: c.y, z1: c.z }, `${s.template.id} cell`);
      for (const o of stampObjects(s)) {
        const a = assets.get(objects.get(o.itemType)!.assetId)!;
        const [fw, fd] = o.rotation % 2 ? [a.footprint.depth, a.footprint.width] : [a.footprint.width, a.footprint.depth];
        const h = Math.max(1, Math.ceil(a.boundsMeters.max.y / bm));
        take({ x0: o.x, y0: o.y, z0: o.z, x1: o.x + fw - 1, y1: o.y + h - 1, z1: o.z + fd - 1 }, `${o.itemType} box`);
      }
    }
    const hits: string[] = [];
    const check = (b: Box, what: string) => {
      for (let y = b.y0; y <= b.y1; y++)
        for (let z = b.z0; z <= b.z1; z++)
          for (let x = b.x0; x <= b.x1; x++) {
            const by = taken.get(`${x},${y},${z}`);
            if (by) hits.push(`${what} at ${x},${y},${z} meets a ${by}`);
          }
    };
    const pivots = new Map<string, { x: number; y: number; z: number; rotation: number; assetId: string }>(world.props.map(p => [p.id, p]));
    for (const e of seed.entities.map(x => parse("Entity", x))) {
      if (e.kind === "flora") pivots.set(e.id, { ...e.transform.position, rotation: 0, assetId: e.assetId });
    }
    for (const p of world.props) {
      const a = assets.get(p.assetId)!;
      check(pivotBox(p.x, p.y, p.z, p.rotation, a.footprint.width, a.footprint.depth, Math.max(1, Math.ceil(a.boundsMeters.max.y / bm))), `prop ${p.id} ${p.assetId}`);
    }
    for (const plant of world.plants) {
      const at = pivots.get(plant.ownerId)!;
      check(pivotBox(at.x, at.y, at.z, plant.rotation, plant.width, plant.depth, plant.height), `plant ${plant.ownerId} ${plant.species}`);
    }
    expect(world.plants.length).toBeGreaterThan(1000);
    expect(hits).toEqual([]);
  });
});
