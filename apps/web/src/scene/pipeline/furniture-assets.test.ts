// Plan 6: the fixtures and furniture the cottage places (ladder, door, bed, table, lantern, window)
// follow the voxel-look study. Their footprints come from their voxel bounds, their sizes from the
// study's proportions against the creature, and their colours from the study's ramps only.
import { type AssetDefinition, parse, parseJSON } from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import catalogJson from "../../../../../assets/runtime/manifest.json" with { type: "json" };
import paletteSource from "../../../../../assets/source/palette.json" with { type: "json" };
import type { AssetSource, PartDef } from "../voxel/asset.ts";
import { islandPalette } from "../voxel/palette.ts";
import { buildContext } from "./compile.ts";

const repo = new URL("../../../../../", import.meta.url);
const BLOCK = 0.5;
const NEW = ["furniture.ladder", "furniture.door", "furniture.bed", "furniture.table", "furniture.lantern", "furniture.terminal", "furniture.window"];
/** The lantern's emissive flame colours, the only names outside the study ramps. */
const FLAME = new Set(["glass.glow", "lantern.glow"]);

const catalog = parse("AssetManifest", catalogJson);
function asset(id: string): AssetDefinition {
  const a = catalog.assets.find(d => d.assetId === id);
  if (!a) throw new Error(`${id} is not in the catalog`);
  return a;
}
const extentX = (a: AssetDefinition) => a.boundsMeters.max.x - a.boundsMeters.min.x;
const extentZ = (a: AssetDefinition) => a.boundsMeters.max.z - a.boundsMeters.min.z;
const height = (a: AssetDefinition) => a.boundsMeters.max.y - a.boundsMeters.min.y;

/** Palette names painted into every part grid of the asset's source, children included. */
async function colourNames(id: string): Promise<string[]> {
  const mod = (await import(new URL(asset(id).source.path, repo).href)) as { default: AssetSource };
  const used = new Set<number>();
  const visit = (parts: PartDef[]) => {
    for (const p of parts) {
      if (p.grid) for (const c of p.grid.data) if (c !== 0) used.add(c);
      visit(p.children ?? []);
    }
  };
  visit(mod.default.build(buildContext(islandPalette)).parts);
  return [...used].sort((a, b) => a - b).map(i => islandPalette.get(i).name);
}

describe("plan 6 furniture", () => {
  it("derives each new object's footprint from its voxel bounds", () => {
    for (const id of NEW) {
      const a = asset(id);
      expect(a.footprint, id).toEqual({ width: Math.ceil(extentX(a) / BLOCK), depth: Math.ceil(extentZ(a) / BLOCK) });
      // The pivot is the footprint's bottom centre, so the bounds stay inside the footprint about it.
      const { min, max } = a.boundsMeters;
      expect(min.y, id).toBe(0);
      expect(Math.max(-min.x, max.x), id).toBeLessThanOrEqual(a.footprint.width * BLOCK / 2);
      expect(Math.max(-min.z, max.z), id).toBeLessThanOrEqual(a.footprint.depth * BLOCK / 2);
    }
  });

  it("keeps the door between 1.2 and 1.4 creature heights", () => {
    const r = height(asset("furniture.door")) / height(asset("creature.prototype"));
    expect(r).toBeGreaterThanOrEqual(1.2);
    expect(r).toBeLessThanOrEqual(1.4);
  });

  it("fills the 2-block doorway with a walk-through door", () => {
    const a = asset("furniture.door");
    expect(a.footprint).toEqual({ width: 2, depth: 1 });
    expect(extentX(a)).toBeGreaterThan(BLOCK);
    expect(a.blocksNavigation).toBe(false);
  });

  it("fits a ladder in one block, walk-through", () => {
    const a = asset("furniture.ladder");
    expect([extentX(a), height(a), extentZ(a)].every(v => v <= BLOCK)).toBe(true);
    expect(a.blocksNavigation).toBe(false);
    // Inside the cell's cube, one block tall so a stacked run meets, rails against the back (−Z) face.
    const { min, max } = a.boundsMeters;
    expect([min.x, min.y, min.z, max.x, max.y]).toEqual([-BLOCK / 2, 0, -BLOCK / 2, BLOCK / 2, BLOCK]);
    expect(max.z).toBeLessThanOrEqual(BLOCK / 2);
  });

  it("colours new objects only from study ramps", async () => {
    for (const id of NEW.slice(0, 6)) {
      const names = await colourNames(id);
      expect(names.length, id).toBeGreaterThan(0);
      // The study's budget: a prop over about ten colours is over-detailed.
      expect(names.length, id).toBeLessThanOrEqual(10);
      expect(names.filter(n => !n.startsWith("study_") && !FLAME.has(n)), id).toEqual([]);
    }
    expect((await colourNames("furniture.lantern")).filter(n => FLAME.has(n))).not.toEqual([]);
  });

  it("stands the machine's desk within three blocks, with a screen and a stool for the viewer to move", async () => {
    const a = asset("furniture.terminal");
    expect([a.footprint, a.blocksNavigation]).toEqual([{ width: 2, depth: 1 }, true]);
    expect(height(a)).toBeLessThanOrEqual(3 * BLOCK);
    const mod = (await import(new URL(a.source.path, repo).href)) as { default: AssetSource };
    expect(mod.default.build(buildContext(islandPalette)).parts.map((p) => p.name)).toEqual(["desk", "screen", "stool"]);
  });

  it("copies the study ramps verbatim", () => {
    const study = JSON.parse(readFileSync(new URL("assets/source/blocks/study-ramps.json", repo), "utf8")) as {
      source: string; copied: string; sha256: string; ramps: Record<string, string[]>;
    };
    expect(study.source).toMatch(/voxel-look-reference\/analysis\/palette\.json$/);
    expect(study.sha256).toMatch(/^[0-9a-f]{64}$/);
    expect(Object.keys(study.ramps)).toEqual(["wood", "clay", "stone", "rock"]);
    const expected = Object.entries(study.ramps).flatMap(([ramp, hexes]) =>
      hexes.map((hex, i) => ({ name: `study_${ramp}_${i + 1}`, hex })));
    // Every study_* palette entry is one ramp tone, with the same hex, and every tone has one,
    // appended after the version 4 colours so no existing index moves. Later colours, the flames', follow them.
    expect(paletteSource.colors.filter(c => c.name.startsWith("study_"))).toEqual(expected);
    expect(paletteSource.colors.slice(189, 189 + expected.length)).toEqual(expected);
    expect(paletteSource.version).toBe(7);
  });
});

describe("things to live with, and finds", () => {
  const { workshop: { objects }, finds } = parseJSON("WorldManifest", readFileSync(new URL("worlds/island/manifest.json", repo), "utf8"));
  const trade = finds!.trade!;
  const goods = trade.orders.filter(order => order.once).flatMap(order => order.gives.map(gift => gift.itemType));
  const FURNITURE = ["chest", "chair", "shelf", "rug", "vase", "flower_pot", "flag", "scarecrow", "birdhouse", "wind_chime", "sundial", "bell", "book", "telescope", "glass_lamp"].map((n) => `furniture.${n}`);
  const FINDS = objects.map((o) => o.assetId).filter((id) => id.startsWith("curio."));
  const parts = async (id: string) => {
    const mod = (await import(new URL(asset(id).source.path, repo).href)) as { default: AssetSource };
    return mod.default.build(buildContext(islandPalette)).parts.map((p) => p.name);
  };

  it("fits each piece into the least room it needs, within a creature's reach", () => {
    for (const id of FURNITURE) {
      const a = asset(id);
      expect(a.footprint, id).toEqual({ width: Math.ceil(extentX(a) / BLOCK), depth: Math.ceil(extentZ(a) / BLOCK) });
      // It is placed from the ground, two metres around: no block of its box is farther up.
      expect(height(a), id).toBeLessThanOrEqual(4 * BLOCK);
    }
  });

  it("lays the finds on one block, small, and larger than life all the same", () => {
    expect(FINDS).toHaveLength(16);
    for (const id of FINDS) {
      const a = asset(id);
      expect([a.footprint, a.blocksNavigation], id).toEqual([{ width: 1, depth: 1 }, false]);
      expect(height(a), id).toBeLessThanOrEqual(0.65);
      expect(Math.max(extentX(a), extentZ(a)), id).toBeGreaterThanOrEqual(0.3);
    }
  });

  it("stands a stove in a room: two by two blocks, four high with its pipe, and its flames where the viewer finds them", async () => {
    const a = asset("station.stove");
    expect([a.footprint, a.blocksNavigation, a.boundsMeters.min.y, height(a)]).toEqual([{ width: 2, depth: 2 }, true, 0, 4 * BLOCK]);
    const mod = (await import(new URL(a.source.path, repo).href)) as { default: AssetSource };
    const { parts } = mod.default.build(buildContext(islandPalette)), burns = parts.find((p) => p.name === "working")!;
    expect(parts.map((p) => p.name)).toEqual(["stove", "idle", "working", "ready"]);
    expect(burns.children!.map((p) => p.name)).toEqual(["tongue_1", "tongue_2", "tongue_3", "pipe", "flame"]);
    // The smoke leaves where the pipe ends.
    expect(burns.children!.find((p) => p.name === "pipe")!.at![1]).toBe(height(a) * 16);
  });

  it("has the parts and places that the viewer moves and fills", async () => {
    expect(await parts("furniture.chest")).toEqual(["chest", "contents", "lid"]);
    expect(await parts("furniture.flag")).toEqual(["pole", "cloth"]);
    expect(await parts("furniture.book")).toEqual(["shut", "open"]);
    expect((await parts("furniture.wind_chime")).filter((n) => n.startsWith("swing_"))).toHaveLength(4);
    expect((await parts("furniture.glass_lamp")).at(-1)).toBe("flame");
    // One sits on the chair as high as on the stool.
    expect(asset("furniture.chair").attachmentPoints).toEqual([expect.objectContaining({ name: "seat", position: expect.objectContaining({ y: height(asset("furniture.stool")) }) })]);
    expect(asset("item.tool.drum").attachmentPoints.map((p) => p.name)).toEqual(["grip", "skin"]);
  });

  it("fits the trading boat on six by three blocks with a writing surface facing +Z at the bow", () => {
    const boat = asset(trade.assetId);
    expect(boat.category).toBe("structure");
    expect(boat.blocksNavigation).toBe(true);
    expect(boat.footprint).toEqual({ width: 6, depth: 3 });
    expect(boat.boundsMeters.min.y).toBe(0);
    expect(height(boat)).toBe(3);
    expect(extentX(boat)).toBe(boat.footprint.width * BLOCK);
    expect(extentZ(boat)).toBeLessThanOrEqual(boat.footprint.depth * BLOCK);
    const v = catalog.voxelSizeMeters;
    expect(boat.attachmentPoints).toContainEqual({ name: "face", position: { x: 15 * v, y: 20 * v, z: 2 * v }, yaw: 0 });
  });

  it("gives each one-off reward a placeable model and hangs the kite and lantern in the wind", async () => {
    expect(new Set(goods).size).toBe(8);
    for (const id of goods) {
      expect(objects.find(o => o.itemType === id)?.assetId, id).toBe(id);
      expect(asset(id).runtime, id).toBeDefined();
    }
    const mod = (await import(new URL(asset("furniture.kite").source.path, repo).href)) as { default: AssetSource };
    const sail = mod.default.build(buildContext(islandPalette)).parts.find(p => p.name === "swing_1");
    expect(sail?.children?.map(p => p.name)).toContain("swing_2");
    expect(await parts("furniture.paper_lantern")).toContain("swing_1");
  });

  it("shines only where the workshop gives light", async () => {
    for (const id of [...FURNITURE, ...FINDS, ...goods]) {
      const glows = (await colourNames(id)).filter((n) => islandPalette.get(islandPalette.index(n)).emissive > 0);
      expect(glows.length > 0, id).toBe(objects.some((o) => o.assetId === id && o.lightPermille !== undefined));
    }
  });
});
