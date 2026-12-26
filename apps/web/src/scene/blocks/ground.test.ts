import {
  chunkFingerprint,
  encodeRuns,
  parse,
  worldFingerprint,
  type BlockChunk,
  type BlockPos,
  type BlockRules,
  type BlockWorld,
  type WaterBody,
} from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { Ground } from "./ground.ts";
import { BlockStore } from "./store.ts";
import type { BlockPublication } from "./sync.ts";
import { Authority, breachThePond, digAHole, digBesideTheSpring, springSpreads, tinyRules } from "./test-authority.ts";
import { body, editBetween, editFixture, fixture as sharedFixture, TEST_SLURRY, type Setter } from "./test-fixture.ts";

const islandRules = (): BlockRules => structuredClone(parse("WorldManifest", islandManifest).blocks);

// A 32 x 32 x 32 block volume at origin (-4, -2, -4) m: 0.5 m blocks, so x and z span [-4, 12) m
// and y spans [-2, 14) m. Block (bx, by, bz) has its minimum corner at (-4 + bx/2, -2 + by/2, -4 + bz/2).
const SIZE = 32;
const topOf = (by: number): number => -2 + (by + 1) * 0.5;

interface Fixture {
  readonly store: BlockStore;
  readonly rules: BlockRules;
  readonly ground: Ground;
}

/**
 * Builds a verified store: `fill` writes blocks by slug into a dense array, `water` names the bodies.
 * test-fixture.ts gives each pool its volume and sets contact wetness (plan 5, W1, W8).
 */
function fixture(fill: (set: (x: number, y: number, z: number, slug: string) => void) => void, water: WaterBody[], extra: typeof TEST_SLURRY[] = []): Fixture {
  return sharedFixture(fill, water, { x: SIZE, y: SIZE, z: SIZE }, { x: -4, y: -2, z: -4 }, extra);
}

const pool = (id: string, anchor: BlockPos): WaterBody => ({ id, kind: "pool", anchor, levelMm: 1000, volumeLiters: 0, falls: [] });

/** Stone floor y 0..3 everywhere; the tests add to it. */
function floor(set: (x: number, y: number, z: number, slug: string) => void): void {
  for (let x = 0; x < SIZE; x++) for (let z = 0; z < SIZE; z++) for (let y = 0; y < 4; y++) set(x, y, z, "stone");
}

describe("bounds", () => {
  const f = fixture(floor, []);
  const g = f.ground;
  it("finds the block at the minimum corner and nothing just below it", () => {
    expect(g.exterior(-4, -4)?.block).toEqual({ x: 0, y: 3, z: 0 });
    expect(g.exterior(-3.9999, -3.9999)?.block).toEqual({ x: 0, y: 3, z: 0 });
    expect(g.exterior(-4.0001, 0)).toBeUndefined();
    expect(g.exterior(0, -4.0001)).toBeUndefined();
    expect(g.supportBelow(-4.0001, 5, 0)).toBeUndefined();
    expect(g.exterior(-100, -100)).toBeUndefined(); // never clamped onto an edge cell
  });
  it("switches block exactly at a block boundary, and excludes the far face", () => {
    expect(g.exterior(-3.5, -4)?.block.x).toBe(1);
    expect(g.exterior(-3.5001, -4)?.block.x).toBe(0);
    expect(g.exterior(11.9999, 11.9999)?.block).toEqual({ x: 31, y: 3, z: 31 });
    expect(g.exterior(12, 0)).toBeUndefined();
    expect(g.exterior(0, 12)).toBeUndefined();
  });
  it("handles probes at the floor and above the ceiling of the volume", () => {
    expect(g.supportBelow(0, -2.0001, 0)).toBeUndefined();
    expect(g.supportBelow(0, -2, 0)).toBeUndefined(); // a top at or below the floor face does not exist
    expect(g.supportBelow(0, -1.5, 0)).toBeUndefined(); // block 0 is buried
    expect(g.supportBelow(0, 0, 0)?.block.y).toBe(3);
    expect(g.supportBelow(0, 1000, 0)?.block.y).toBe(3);
    expect(g.supportBelow(NaN, 5, 0)).toBeUndefined();
    expect(g.exterior(0, Infinity)).toBeUndefined();
    expect(g.supportBelow(0, NaN, 0)).toBeUndefined();
  });
  it("reports top Y in metres and the material index", () => {
    const hit = g.exterior(0, 0)!;
    expect(hit.topY).toBe(topOf(3));
    expect(f.store.materials[hit.material]).toBe("stone");
  });
});

describe("a cave", () => {
  const f = fixture((set) => {
    for (let x = 0; x < SIZE; x++) for (let z = 0; z < SIZE; z++) for (let y = 0; y < 20; y++) set(x, y, z, "stone");
    for (let y = 8; y < 12; y++) set(10, y, 10, "air"); // a pocket 4 blocks high under 8 blocks of rock
  }, []);
  const x = -4 + 10 * 0.5 + 0.25;
  const z = x;
  it("gives the cave floor to a probe inside the cave", () => {
    const hit = f.ground.supportBelow(x, -2 + 10 * 0.5 + 0.1, z)!;
    expect(hit.block).toEqual({ x: 10, y: 7, z: 10 });
    expect(hit.topY).toBe(topOf(7));
  });
  it("gives the cave floor, not the ceiling, to a probe inside the rock above it", () => {
    expect(f.ground.supportBelow(x, -2 + 16 * 0.5 + 0.1, z)?.block.y).toBe(7);
  });
  it("gives the surface to the exterior and to a probe above it", () => {
    expect(f.ground.exterior(x, z)?.block.y).toBe(19);
    expect(f.ground.supportBelow(x, 13, z)?.block.y).toBe(19);
  });
});

describe("two walkable levels in one column, and a thin deck over a lower bank", () => {
  // Column (8, 8): a bank (top of block 3) and a one-block deck at block 14.
  // Column (9, 8): the bank, a lower deck at block 8 and an upper deck at block 12.
  const f = fixture((set) => {
    floor(set);
    set(8, 14, 8, "plank");
    set(9, 8, 8, "plank");
    set(9, 12, 8, "plank");
  }, []);
  const g = f.ground;
  const cx = (b: number): number => -4 + b * 0.5 + 0.25;
  it("returns the bank to a creature under the deck, and the deck to a prop above it", () => {
    expect(g.supportBelow(cx(8), topOf(9), cx(8))?.block.y).toBe(3);
    expect(g.supportBelow(cx(8), topOf(14) + 0.01, cx(8))?.block.y).toBe(14);
    expect(g.exterior(cx(8), cx(8))?.block.y).toBe(14); // a column maximum is the deck
  });
  it("picks the supporting face of the bank and deck and cycles the layers in that column", () => {
    const normal = { x: 0, y: 1, z: 0 };
    const bank = { x: 8, y: 3, z: 8 }, deck = { ...bank, y: 14 };
    expect(g.supportAtFace({ x: cx(8), y: topOf(3), z: cx(8) }, normal)).toEqual(bank);
    expect(g.supportAtFace({ x: cx(8), y: topOf(14), z: cx(8) }, normal)).toEqual(deck);
    expect(g.nextLayer(deck)).toEqual(bank);
    expect(g.nextLayer(bank)).toEqual(deck);
  });
  it("inspects the clicked wall or ceiling while the lab still finds its supporting bed", () => {
    const p = { x: cx(8), y: topOf(13), z: cx(8) }, down = { x: 0, y: -1, z: 0 };
    expect(g.solidAtFace(p, down)).toEqual({ x: 8, y: 14, z: 8 });
    expect(g.supportAtFace(p, down)).toEqual({ x: 8, y: 3, z: 8 });
    const wall = fixture(set => {
      floor(set);
      set(8, 4, 8, "stone");
      set(8, 5, 8, "plank");
    }, []).ground;
    const side = { x: 0.5, y: 0.25, z: cx(8) }, out = { x: 1, y: 0, z: 0 };
    expect(wall.solidAtFace(side, out)).toEqual({ x: 8, y: 4, z: 8 });
    expect(wall.supportAtFace(side, out)).toEqual({ x: 8, y: 5, z: 8 });
    expect(wall.solidAtFace(side, { ...out, x: -1 })).toBeUndefined(); // air
    expect(wall.solidAtFace({ ...side, x: -4 }, out)).toBeUndefined();
  });
  it("includes a top exactly at the probe and excludes one a hair above it", () => {
    expect(g.supportBelow(cx(8), topOf(14), cx(8))?.block.y).toBe(14);
    expect(g.supportBelow(cx(8), topOf(14) - 0.0001, cx(8))?.block.y).toBe(3);
  });
  it("finds the nearest level among several", () => {
    expect(g.supportBelow(cx(9), topOf(13), cx(8))?.block.y).toBe(12);
    expect(g.supportBelow(cx(9), topOf(11), cx(8))?.block.y).toBe(8);
    expect(g.supportBelow(cx(9), topOf(7), cx(8))?.block.y).toBe(3);
    expect(g.supportBelow(cx(9), topOf(12) - 0.2, cx(8))?.block.y).toBe(8);
  });
  it("does not see a deck that has a block on it as exposed", () => {
    const g2 = fixture((set) => {
      floor(set);
      set(8, 8, 8, "plank");
      set(8, 9, 8, "plank");
    }, []).ground;
    expect(g2.supportBelow(cx(8), topOf(9), cx(8))?.block.y).toBe(9);
    expect(g2.supportBelow(cx(8), topOf(8), cx(8))?.block.y).toBe(3); // block 8 is covered by block 9
  });
  it("lets a solid block under water be the support", () => {
    const g3 = fixture((set) => {
      floor(set);
      set(5, 4, 5, "water");
    }, [pool("wb_a", { x: 5, y: 4, z: 5 })]).ground;
    expect(g3.supportBelow(cx(5), topOf(4), cx(5))?.block.y).toBe(3);
    expect(g3.exterior(cx(5), cx(5))?.block.y).toBe(3);
  });
});

describe("water bodies", () => {
  // Body A spans x 12..19 (the chunk edge is at 16), body B x 26..28 at the same height, y 4..5.
  const f = fixture((set) => {
    floor(set);
    for (const y of [4, 5]) for (const z of [6, 7]) {
      for (let x = 12; x <= 19; x++) set(x, y, z, "water");
      for (let x = 26; x <= 28; x++) set(x, y, z, "water");
    }
  }, [pool("wb_a", { x: 12, y: 4, z: 6 }), pool("wb_b", { x: 26, y: 4, z: 6 })]);
  const g = f.ground;
  it("labels a region that crosses a chunk edge as one body", () => {
    expect(g.waterAtCell({ x: 12, y: 4, z: 6 })?.id).toBe("wb_a");
    expect(g.waterAtCell({ x: 15, y: 5, z: 7 })?.id).toBe("wb_a");
    expect(g.waterAtCell({ x: 16, y: 4, z: 6 })?.id).toBe("wb_a");
    expect(g.waterAtCell({ x: 19, y: 5, z: 7 })?.id).toBe("wb_a");
  });
  it("keeps two disconnected bodies at the same height apart", () => {
    expect(g.waterAtCell({ x: 26, y: 4, z: 6 })?.id).toBe("wb_b");
    expect(g.waterAtCell({ x: 28, y: 5, z: 7 })?.id).toBe("wb_b");
    expect(g.waterAtCell({ x: 22, y: 4, z: 6 })).toBeUndefined();
  });
  it("returns the store's body object, and absence for dry, solid and outside cells", () => {
    expect(g.waterAtCell({ x: 12, y: 4, z: 6 })).toBe(f.store.waterBody("wb_a"));
    expect(g.waterAtCell({ x: 12, y: 6, z: 6 })).toBeUndefined(); // air above
    expect(g.waterAtCell({ x: 12, y: 3, z: 6 })).toBeUndefined(); // stone below
    expect(g.waterAtCell({ x: -1, y: 4, z: 6 })).toBeUndefined();
    expect(g.waterAtCell({ x: 32, y: 4, z: 6 })).toBeUndefined();
    expect(g.waterAtCell({ x: 12, y: 32, z: 6 })).toBeUndefined();
    expect(g.waterAtCell({ x: 12.5, y: 4, z: 6 })).toBeUndefined();
  });
  it("separates two bodies joined only diagonally", () => {
    const d = fixture((set) => {
      floor(set);
      set(2, 4, 2, "water");
      set(3, 4, 3, "water");
    }, [pool("wb_c", { x: 2, y: 4, z: 2 }), pool("wb_d", { x: 3, y: 4, z: 3 })]).ground;
    expect(d.waterAtCell({ x: 2, y: 4, z: 2 })?.id).toBe("wb_c");
    expect(d.waterAtCell({ x: 3, y: 4, z: 3 })?.id).toBe("wb_d");
  });
});

describe("publications", () => {
  const seq = (n: number): number => n;
  function start() {
    const auth = new Authority();
    const rules = tinyRules();
    const store = BlockStore.fromFull(auth.download(), rules);
    return { auth, rules, store, ground: Ground.fromStore(store, rules) };
  }
  /** An edit publication; none of these edits makes a cell liquid, so it names no cell's body. */
  function publish(prev: BlockStore, next: BlockStore, changedCells: readonly BlockPos[] | undefined): BlockPublication {
    return {
      kind: "edit",
      store: next,
      previous: prev,
      changedChunks: prev.changedChunks(next),
      changedBodies: prev.changedBodies(next),
      changedCells,
      cellBodies: changedCells === undefined ? undefined : [],
      changedScenery: [],
    };
  }
  /** Asserts two Grounds answer alike in every column and every cell of the tiny volume. */
  function same(a: Ground, b: Ground): void {
    const s = a.store.volume.size;
    const o = a.store.volume.origin;
    for (let bx = 0; bx < s.x; bx++) {
      for (let bz = 0; bz < s.z; bz++) {
        const x = o.x + bx * 0.5 + 0.25, z = o.z + bz * 0.5 + 0.25;
        expect(a.exterior(x, z)).toEqual(b.exterior(x, z));
        expect(a.supportBelow(x, 100, z)).toEqual(b.supportBelow(x, 100, z));
        for (let by = 0; by < s.y; by++) {
          expect(a.waterAtCell({ x: bx, y: by, z: bz })?.id).toBe(b.waterAtCell({ x: bx, y: by, z: bz })?.id);
        }
      }
    }
  }

  it("invalidates the columns an edit touched and matches a fresh Ground", () => {
    const { auth, store, ground, rules } = start();
    const hole = { x: 24, z: 24 };
    const x = store.volume.origin.x + hole.x * 0.5 + 0.25, z = store.volume.origin.z + hole.z * 0.5 + 0.25;
    const before = ground.exterior(x, z)!; // warms the column cache
    same(ground, ground);
    const change = auth.edit(seq(1), digAHole(auth));
    const applied = store.applyChange(change, 1);
    const next = ground.update(publish(store, applied.store, applied.changedCells));
    expect(next.exterior(x, z)!.topY).toBeLessThan(before.topY);
    expect(ground.exterior(x, z)).toEqual(before); // the old Ground still answers for its own store
    same(next, Ground.fromStore(applied.store, rules));
    expect(next.stats.incremental).toBe(true);
    expect(next.stats.unlabeledWater).toBe(0);
  });

  it("adopts an edit that touches no chunk (a clear), and the next edit stays incremental", () => {
    const { auth, store, ground, rules } = start();
    const clear = store.applyChange(auth.edit(seq(1), { cause: "clear", scenery: [{ id: "scn_000001", cleared: true }] }), 1);
    expect(clear.changedChunks).toEqual([]);
    const g1 = ground.update(publish(store, clear.store, clear.changedCells));
    expect(g1.store).toBe(clear.store);
    expect(g1.stats.incremental).toBe(true);
    same(g1, ground);
    const dig = clear.store.applyChange(auth.edit(seq(2), digAHole(auth)), 2);
    const g2 = g1.update(publish(clear.store, dig.store, dig.changedCells));
    expect(g2.stats.incremental).toBe(true);
    same(g2, Ground.fromStore(dig.store, rules));
  });

  it("drops a drained body and re-points the spring's falls", () => {
    const { auth, store, ground, rules } = start();
    const pool = store.waterBody("wb_pool")!;
    expect(ground.waterAtCell(pool.anchor)?.id).toBe("wb_pool");
    const change = auth.edit(seq(1), breachThePond(auth));
    const applied = store.applyChange(change, 1);
    const next = ground.update(publish(store, applied.store, applied.changedCells));
    expect(next.waterAtCell(pool.anchor)).toBeUndefined();
    expect(next.waterAtCell(store.waterBody("wb_spring")!.anchor)?.falls.map((f) => f.to)).toEqual(["wb_sea", "wb_sea", "wb_sea", "wb_sea"]);
    expect(next.waterAtCell(store.waterBody("wb_sea")!.anchor)?.id).toBe("wb_sea");
    same(next, Ground.fromStore(applied.store, rules));
    expect(next.stats.unlabeledWater).toBe(0);
  });

  it("returns the new body object when only its level changed and no chunk did", () => {
    const { store, ground } = start();
    const sea = store.waterBody("wb_sea")!;
    const applied = store.applyChange(
      { cells: [], wet: [], bodies: [{ ...structuredClone(sea), levelMm: sea.levelMm + 125 }], removedBodies: [], chunks: [], scenery: [] },
      1,
    );
    const pub = publish(store, applied.store, undefined);
    expect(pub.changedChunks).toEqual([]);
    expect(pub.changedBodies).toEqual(["wb_sea"]);
    const next = ground.update(pub);
    expect(next.waterAtCell(sea.anchor)?.levelMm).toBe(sea.levelMm + 125);
    expect(ground.waterAtCell(sea.anchor)?.levelMm).toBe(sea.levelMm);
  });

  it("rebuilds everything for a baseline and for a publication that does not follow its store", () => {
    const { auth, store, ground, rules } = start();
    const applied = store.applyChange(auth.edit(seq(1), digAHole(auth)), 1);
    const base = ground.update({ ...publish(store, applied.store, undefined), kind: "baseline" });
    expect(base.stats.incremental).toBe(false);
    same(base, Ground.fromStore(applied.store, rules));
    const stranger = ground.update(publish(BlockStore.fromFull(auth.download(), rules), applied.store, undefined));
    expect(stranger.stats.incremental).toBe(false);
  });
});

/** Asserts two Grounds name the same body, or none, for every cell of their volume. */
function sameLabels(a: Ground, b: Ground): void {
  const s = a.store.volume.size;
  for (let y = 0; y < s.y; y++)
    for (let z = 0; z < s.z; z++)
      for (let x = 0; x < s.x; x++) {
        const p = a.waterAtCell({ x, y, z })?.id, q = b.waterAtCell({ x, y, z })?.id;
        if (p !== q) expect.fail(`(${x},${y},${z}): ${p} against ${q}`);
      }
}

/** The Ground of the same world from a store with no verified labels: Ground floods every body itself. */
function flooded(f: Fixture): Ground {
  const nothing = { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [] };
  const g = Ground.fromStore(f.store.applyChange(nothing, f.store.eventCursor + 1).store, f.rules);
  expect(g.stats.bodiesLabelled).toBe(f.store.water.length);
  return g;
}

describe("incremental labels (plan 5, V1)", () => {
  // Each edit is the difference of two verified worlds; the after world's verified labels are the oracle.
  const level = 200; // 200 mm into layer 4 (bottom 0 mm): a level every region below reaches

  it("a flow event beside the sea relabels only its own cells", () => {
    // Review focus 4. A 1,280-cell sea west of x 20 spreads into a two-cell pit dug into the coast.
    const pit = [{ x: 20, y: 4, z: 5 }, { x: 21, y: 4, z: 5 }];
    const coast = (filled: boolean) => fixture((set) => {
      floor(set);
      for (let x = 0; x < SIZE; x++) for (let z = 0; z < SIZE; z++) for (const y of [4, 5]) set(x, y, z, x < 20 ? "water" : "stone");
      for (const p of pit) set(p.x, p.y, p.z, filled ? "water" : "air");
    }, [body("wb_sea", { x: 0, y: 4, z: 0 }, 875, "sea")]);
    const before = coast(false), after = coast(true);
    const { change, pub, ground } = editBetween(before, after);
    expect(change.cells.map((c) => [c.pos, c.body])).toEqual(pit.map((p) => [p, "wb_sea"]));
    expect(change.bodies).toEqual([]);
    expect(pub.cellBodies).toEqual(pit.map((pos) => ({ pos, body: "wb_sea" })));
    expect(ground.stats.incremental).toBe(true);
    expect(ground.stats.relabelledCells).toBe(change.cells.length);
    expect(ground.stats.bodiesLabelled).toBe(0);
    expect(ground.waterAtCell(pit[1]!)?.id).toBe("wb_sea");
    sameLabels(ground, after.ground);
  });

  describe("a merge relabels only the absorbed body", () => {
    // wb_s (x 4..9) and wb_f000001 (x 11..12) in one row of layer 4; water fills the gap at x 10 and
    // the survivor takes the absorbed body's cells and volume (plan 5, W5).
    const row = (gap: boolean, water: WaterBody[]) => fixture((set) => {
      floor(set);
      for (let x = 4; x <= 12; x++) if (x !== 10 || gap) set(x, 4, 4, "water");
    }, water);
    const before = row(false, [body("wb_f000001", { x: 11, y: 4, z: 4 }, level), body("wb_s", { x: 4, y: 4, z: 4 }, level)]);
    const after = row(true, [body("wb_s", { x: 4, y: 4, z: 4 }, level)]);
    const absorbed = 2;
    for (const [named, by] of [["the survivor", undefined], ["the absorbed body (robustness)", "wb_f000001"]] as const) {
      it(`when the connecting write names ${named}`, () => {
        // `body` names the cell's owner after the step's merges: the survivor. Naming the
        // absorbed body is outside that contract; the viewer still labels it, as robustness.
        const { change, ground } = editBetween(before, after, by === undefined ? {} : { body: () => by });
        expect(change.cells).toHaveLength(1);
        expect(change.cells[0]!.body).toBe(by ?? "wb_s");
        expect(change.removedBodies).toEqual(["wb_f000001"]);
        expect(change.bodies.map((b) => b.id)).toEqual(["wb_s"]);
        expect(ground.stats.incremental).toBe(true);
        // The absorbed body's cells, plus the event's own write.
        expect(ground.stats.relabelledCells).toBe(absorbed + change.cells.length);
        expect(ground.stats.bodiesLabelled).toBe(0);
        expect(ground.bodyChunks("wb_f000001")).toEqual([]);
        sameLabels(ground, after.ground);
      });
    }
  });

  it("a part a split leaves that a merge takes in the same step joins its new body", () => {
    // A cobble at x 7 cuts wb_a (x 4..9); water at x 10..11 joins its cut-off part to wb_b (x 12..13).
    // The authority's split body is absorbed within the step, so no new body names the part.
    const row = (after: boolean) => fixture((set) => {
      floor(set);
      for (let x = 4; x <= 13; x++) {
        if (x === 7 && after) set(x, 4, 4, "cobble");
        else if (x < 10 || x > 11 || after) set(x, 4, 4, "water");
      }
    }, [body("wb_a", { x: 4, y: 4, z: 4 }, level), body("wb_b", { x: 12, y: 4, z: 4 }, level)]);
    const { change, ground } = editBetween(row(false), row(true));
    expect(change.cells.map((c) => [c.pos.x, c.body])).toEqual([[7, undefined], [10, "wb_b"], [11, "wb_b"]]);
    expect(change.removedBodies).toEqual([]);
    expect(ground.stats.incremental).toBe(true);
    expect(ground.stats.bodiesLabelled).toBe(0);
    sameLabels(ground, row(true).ground);
    expect(ground.waterAtCell({ x: 8, y: 4, z: 4 })?.id).toBe("wb_b");
    expect(ground.bodyChunks("wb_a")).toEqual([0]);
  });

  // wb_k's row of layer 4 is cut at x 8 by a cobble: x 4..7 holds its anchor, x 9..12 a pending seed.
  const cut = (water: WaterBody[]) => fixture((set) => {
    floor(set);
    for (let x = 4; x <= 12; x++) set(x, 4, 4, x === 8 ? "cobble" : "water");
  }, water);
  const pendingK = cut([{ ...body("wb_k", { x: 4, y: 4, z: 4 }, level), pending: [{ x: 9, y: 4, z: 4 }] }]);

  it("a split floods only the new body from its anchor", () => {
    const after = cut([body("wb_f000001", { x: 9, y: 4, z: 4 }, level), body("wb_k", { x: 4, y: 4, z: 4 }, level)]);
    const { change, ground } = editBetween(pendingK, after);
    expect(change.cells).toEqual([]);
    expect(change.bodies.map((b) => b.id)).toEqual(["wb_f000001", "wb_k"]);
    expect(ground.stats.incremental).toBe(true);
    expect(ground.stats.bodiesLabelled).toBe(1);
    expect(ground.stats.relabelledCells).toBe(4);
    expect(ground.waterAtCell({ x: 12, y: 4, z: 4 })?.id).toBe("wb_f000001");
    expect(ground.waterAtCell({ x: 7, y: 4, z: 4 })?.id).toBe("wb_k");
    expect(ground.bodyChunks("wb_f000001")).toEqual([0]);
    sameLabels(ground, after.ground);
  });

  it("pending seeds label both components", () => {
    // From verifyWorld's labels (a full download), and from Ground's own flood (a derived store).
    for (const g of [pendingK.ground, flooded(pendingK)]) {
      expect(g.waterAtCell({ x: 5, y: 4, z: 4 })?.id).toBe("wb_k");
      expect(g.waterAtCell({ x: 11, y: 4, z: 4 })?.id).toBe("wb_k");
      expect(g.waterAtCell({ x: 8, y: 4, z: 4 })).toBeUndefined();
      sameLabels(g, pendingK.ground);
    }
  });

  it("two liquids face to face label as two bodies", () => {
    // Plan 5, L2: a region floods its anchor's liquid only.
    const f = fixture((set: Setter) => {
      floor(set);
      for (const z of [4, 5]) {
        for (let x = 4; x <= 7; x++) set(x, 4, z, "water");
        for (let x = 8; x <= 11; x++) set(x, 4, z, "test_slurry");
      }
    }, [body("wb_slurry", { x: 8, y: 4, z: 4 }, level), body("wb_water", { x: 4, y: 4, z: 4 }, level)], [TEST_SLURRY]);
    for (const g of [f.ground, flooded(f)]) {
      expect(g.waterAtCell({ x: 7, y: 4, z: 5 })?.id).toBe("wb_water");
      expect(g.waterAtCell({ x: 8, y: 4, z: 5 })?.id).toBe("wb_slurry");
      sameLabels(g, f.ground);
    }
  });

  it("labels everything again when an edit's liquid cell touches no live body", () => {
    // An inconsistent edit: a water cell alone, named for a body the store does not hold.
    const f = fixture((set) => {
      floor(set);
      set(5, 4, 5, "water");
    }, [body("wb_a", { x: 5, y: 4, z: 5 }, level)]);
    const ghost = { x: 20, y: 4, z: 20 };
    const { ground } = editFixture(f, [{ pos: ghost, to: "water", body: "wb_ghost" }]);
    expect(ground.stats.incremental).toBe(false);
    expect(ground.waterAtCell(ghost)).toBeUndefined();
    expect(ground.waterAtCell({ x: 5, y: 4, z: 5 })?.id).toBe("wb_a");
  });

  it("labels everything again when a nameless write makes a cell liquid", () => {
    // I19: only a write that keeps its cell's liquid may omit `body`. The decoder refuses this
    // event; Ground does not rely on it, and falls back to a full relabel.
    const f = fixture((set) => {
      floor(set);
      set(5, 4, 5, "water");
    }, [body("wb_a", { x: 5, y: 4, z: 5 }, level)]);
    const spread = { x: 6, y: 4, z: 5 };
    const { pub, ground } = editFixture(f, [{ pos: spread, to: "water" }]);
    expect(pub.cellBodies).toEqual([]);
    expect(ground.stats.incremental).toBe(false);
    expect(ground.waterAtCell(spread)?.id).toBe("wb_a");
  });

  it("a flow publication that writes only liquid moves only liquid", () => {
    // What lets the scene skip the terrain remesh, the shadow ground and the shadow refresh.
    const a = new Authority();
    const rules = tinyRules();
    const store = BlockStore.fromFull(a.download(), rules);
    const ground = Ground.fromStore(store, rules);
    const dig = store.applyChange(a.edit(1, digBesideTheSpring(a)), 1);
    const dug: BlockPublication = { kind: "edit", previous: store, ...dig };
    expect(ground.movesOnlyLiquid(dug)).toBe(false); // dirt became air
    const g1 = ground.update(dug);
    const flow = dig.store.applyChange(a.edit(2, springSpreads(a)), 2);
    const wets: BlockPublication = { kind: "edit", previous: dig.store, ...flow };
    expect(g1.movesOnlyLiquid(wets)).toBe(false); // the spread wets its dirt neighbours
    const g2 = g1.update(wets);
    expect(g2.stats.relabelledCells).toBe(2);
    expect(g2.waterAtCell({ x: 15, y: 12, z: 17 })?.id).toBe("wb_spring");
    sameLabels(g2, Ground.fromStore(BlockStore.fromFull(a.download(), rules), rules));

    // The sea spreading into a pit dug into stone: water over air, and no wet bit moves.
    const coast = (filled: boolean) => fixture((set) => {
      floor(set);
      for (let x = 0; x < 8; x++) for (let z = 0; z < 8; z++) set(x, 4, z, "water");
      if (filled) set(8, 4, 0, "water");
    }, [body("wb_sea", { x: 0, y: 4, z: 0 }, 375, "sea")]);
    const before = coast(false);
    const { pub } = editBetween(before, coast(true));
    expect(before.ground.movesOnlyLiquid(pub)).toBe(true);
    // A level that moves with no cell written moves only liquid; a cleared prop casts a shadow.
    expect(before.ground.movesOnlyLiquid({ ...pub, changedCells: [] })).toBe(true);
    expect(before.ground.movesOnlyLiquid({ ...pub, changedCells: [], changedScenery: ["prop_tree"] })).toBe(false);
    // A solid that becomes another solid keeps its solidity but changes its look.
    const paved = (cobble: boolean) => fixture((set) => {
      floor(set);
      if (cobble) set(20, 3, 20, "cobble");
    }, []);
    const stone = paved(false);
    const pave = editBetween(stone, paved(true));
    expect(pave.change.cells.map((c) => c.pos)).toEqual([{ x: 20, y: 3, z: 20 }]);
    expect(pave.pub.previous).toBe(stone.ground.store);
    expect(stone.ground.movesOnlyLiquid(pave.pub)).toBe(false);
    // Only an edit of the Ground's own store qualifies.
    expect(before.ground.movesOnlyLiquid({ ...pub, kind: "reload" })).toBe(false);
    expect(g2.movesOnlyLiquid(pub)).toBe(false);
  });
});

describe("full-baseline labelling cost", () => {
  it("labels an island-sized sea once and reports its time", () => {
    // 512 x 80 x 512 blocks: a stone layer, a 16-block sea layer, and omitted air above.
    const rules = islandRules();
    const slugs = rules.materials.map((m) => m.slug);
    const grid = { x: rules.volume.size.x / 16, y: rules.volume.size.y / 16, z: rules.volume.size.z / 16 };
    const uniform = (slug: string): { data: string; fingerprint: string } => {
      const values = new Uint16Array(4096).fill(slugs.indexOf(slug));
      return { data: encodeRuns(values), fingerprint: chunkFingerprint(values, null) };
    };
    const stone = uniform("stone");
    const water = uniform("water");
    const air = uniform("air");
    const chunks: BlockChunk[] = [];
    const fps: string[] = new Array<string>(grid.x * grid.y * grid.z).fill(air.fingerprint);
    for (let cz = 0; cz < grid.z; cz++) {
      for (let cx = 0; cx < grid.x; cx++) {
        const lower = cx + grid.x * cz;
        const upper = cx + grid.x * (cz + grid.z * 1);
        fps[lower] = stone.fingerprint;
        fps[upper] = water.fingerprint;
        chunks.push({ i: lower, revision: 0, ...stone }, { i: upper, revision: 0, ...water });
      }
    }
    const sea: WaterBody = { id: "wb_sea", kind: "sea", anchor: { x: 0, y: 16, z: 0 }, levelMm: 0, falls: [] };
    const world: BlockWorld = {
      format: 3, plants: [], worldId: "wld_island", eventCursor: 0, volume: structuredClone(rules.volume), materials: slugs,
      chunks: chunks.sort((a, b) => a.i - b.i), water: [sea], props: [], scatterSeed: 1, fingerprint: worldFingerprint(fps, [sea], [], []),
    };
    const store = BlockStore.fromFull(world, rules);
    const t0 = performance.now();
    const ground = Ground.fromStore(store, rules);
    const total = performance.now() - t0;
    console.info(
      `ground: labelled ${ground.stats.labeledCells} water cells in ${ground.stats.labeledChunks} chunks in ${ground.stats.labelMillis.toFixed(0)} ms (fromStore ${total.toFixed(0)} ms)`,
    );
    expect(ground.stats.labeledCells).toBe(512 * 512 * 16);
    expect(ground.waterAtCell({ x: 511, y: 31, z: 511 })?.id).toBe("wb_sea");
    expect(ground.waterAtCell({ x: 511, y: 32, z: 511 })).toBeUndefined();
    expect(ground.exterior(0, 0)?.block.y).toBe(15);
  }, 60_000);
});

describe("Ground from a verified download", () => {
  it("adopts the water regions verification labelled, equal to its own flood fill", async () => {
    const { islandBlocks } = await import("../fixtures/island-export.ts");
    const { store, rules } = islandBlocks();
    const adopted = Ground.fromStore(store, rules);
    // A derived store carries no verified labels, so its Ground floods every body itself. An edit
    // that changes nothing derives one: a full load would carry the labels again.
    const nothing = { cells: [], wet: [], bodies: [], removedBodies: [], chunks: [], scenery: [] };
    const flooded = Ground.fromStore(store.applyChange(nothing, store.eventCursor + 1).store, rules);
    expect(adopted.stats.bodiesLabelled).toBe(0);
    expect(flooded.stats.bodiesLabelled).toBe(store.water.length);
    expect(adopted.stats.labeledCells).toBe(flooded.stats.labeledCells);
    expect(adopted.stats.labeledChunks).toBe(flooded.stats.labeledChunks);
    const g = store.chunkGrid;
    for (let c = 0; c < store.chunkCount; c++) {
      if (store.verifiedWaterLabels![c] === undefined) continue;
      const cx = c % g.x, cz = Math.floor(c / g.x) % g.z, cy = Math.floor(c / (g.x * g.z));
      for (let i = 0; i < 4096; i++) {
        const pos = { x: cx * 16 + (i & 15), y: cy * 16 + (i >> 8), z: cz * 16 + ((i >> 4) & 15) };
        if (adopted.waterAtCell(pos)?.id !== flooded.waterAtCell(pos)?.id) expect.fail(`cell (${pos.x},${pos.y},${pos.z})`);
      }
    }
  });

  it("relabels an edit of an adopted Ground like an edit of a flooded one", () => {
    const a = new Authority();
    const before = BlockStore.fromFull(a.download(), tinyRules());
    expect(before.verifiedWaterLabels).toBeDefined();
    const ground = Ground.fromStore(before, tinyRules());
    const change = a.edit(1, breachThePond(a));
    const applied = before.applyChange(change, 1);
    const pub: BlockPublication = { kind: "edit", previous: before, ...applied };
    const next = ground.update(pub);
    const truth = Ground.fromStore(applied.store, tinyRules());
    const s = applied.store.volume.size;
    for (let y = 0; y < s.y; y++)
      for (let z = 0; z < s.z; z++)
        for (let x = 0; x < s.x; x++) expect(next.waterAtCell({ x, y, z })?.id, `(${x},${y},${z})`).toBe(truth.waterAtCell({ x, y, z })?.id);
  });
});

describe("Ground.exteriorColumns", () => {
  it("holds the exterior block of every column of a chunk column, as a scan down each column finds it", async () => {
    const { islandBlocks } = await import("../fixtures/island-export.ts");
    const { store, rules } = islandBlocks();
    const ground = Ground.fromStore(store, rules);
    const v = store.volume;
    const solid = new Set(rules.materials.flatMap((m, i) => (m.category === "ground" || m.category === "building" || m.category === "bedrock" ? [i] : [])));
    for (let cz = 0; cz < store.chunkGrid.z; cz += 3)
      for (let cx = 0; cx < store.chunkGrid.x; cx += 3) {
        const heights = ground.exteriorColumns(cx, cz);
        expect(heights).toHaveLength(256);
        for (let k = 0; k < 256; k += 5) {
          const x = cx * 16 + (k & 15), z = cz * 16 + (k >> 4);
          let y = v.size.y - 1;
          while (y >= 0 && !solid.has(store.materialAt({ x, y, z }))) y--;
          if (heights[k] !== y) expect.fail(`column (${x},${z}): ${heights[k]}, scan ${y}`);
          expect(ground.exterior(v.origin.x + (x + 0.5) * v.blockMeters, v.origin.z + (z + 0.5) * v.blockMeters)?.block.y ?? -1).toBe(y);
        }
      }
  });

  it("knows the highest solid block of the volume without filling every column", async () => {
    const { islandBlocks } = await import("../fixtures/island-export.ts");
    const { store, rules } = islandBlocks();
    let highest = -1;
    const all = Ground.fromStore(store, rules);
    for (let cz = 0; cz < store.chunkGrid.z; cz++)
      for (let cx = 0; cx < store.chunkGrid.x; cx++) for (const by of all.exteriorColumns(cx, cz)) highest = Math.max(highest, by);
    expect(highest).toBeGreaterThan(0);
    expect(Ground.fromStore(store, rules).highestSolid()).toBe(highest);
    const empty = fixture(() => {}, []);
    expect(empty.ground.highestSolid()).toBe(-1);
  });
});

describe("label pass stats (T10 M2, M5)", () => {
  // wb_s (x 4..9) and wb_f000001 (x 11..12) in one row of layer 4; water fills the gap at x 10.
  const row = (gap: boolean, water: WaterBody[]) => sharedFixture((set) => {
    for (let x = 0; x < SIZE; x++) for (let z = 0; z < SIZE; z++) for (let y = 0; y < 4; y++) set(x, y, z, "stone");
    for (let x = 4; x <= 12; x++) if (x !== 10 || gap) set(x, 4, 4, "water");
  }, water);
  const before = row(false, [body("wb_f000001", { x: 11, y: 4, z: 4 }, 200), body("wb_s", { x: 4, y: 4, z: 4 }, 200)]);
  const after = row(true, [body("wb_s", { x: 4, y: 4, z: 4 }, 200)]);

  it("counts the cells a merge's search entered beside the labels it wrote", () => {
    const { ground } = editBetween(before, after);
    expect(ground.stats.incremental).toBe(true);
    expect(ground.stats.fallback).toBe(false);
    // The written cell and the absorbed body's two cells are relabelled; the search that places
    // the absorbed cells enters those two, and stops at the survivor's labelled cell.
    expect(ground.stats.relabelledCells).toBe(3);
    expect(ground.stats.visitedCells).toBe(2);
  });

  it("says when an edit's labels could not be followed and everything was labelled again", () => {
    const { pub } = editBetween(before, after);
    // The cell made water names no body (I19): the incremental pass gives up.
    const ground = before.ground.update({ ...pub, cellBodies: [] });
    expect(ground.stats.incremental).toBe(false);
    expect(ground.stats.fallback).toBe(true);
    expect(ground.waterAtCell({ x: 10, y: 4, z: 4 })?.id).toBe("wb_s");
    expect(Ground.fromStore(after.store, after.rules).stats.fallback).toBe(false);
    expect(before.ground.stats.fallback).toBe(false);
  });
});

describe("editFixture keeps wet bits only where contact wetness holds (T2 Minor 7)", () => {
  const dry = () => sharedFixture((set) => {
    for (let x = 0; x < SIZE; x++) for (let z = 0; z < SIZE; z++) for (let y = 0; y < 4; y++) set(x, y, z, "stone");
    set(5, 3, 5, "dirt");
  }, []);

  it("refuses a write that would wet a face-neighbour", () => {
    expect(() => editFixture(dry(), [{ pos: { x: 5, y: 4, z: 5 }, to: "water", body: "wb_x" }])).toThrow(/editFixture: the write at \(5,4,5\) makes \(5,3,5\) wet/);
  });

  it("accepts a write that leaves contact wetness as it is", () => {
    expect(() => editFixture(dry(), [{ pos: { x: 6, y: 4, z: 5 }, to: "stone" }])).not.toThrow();
  });
});

describe("ice footing (W2.1)", () => {
  const pond = () => fixture((set) => {
    floor(set);
    for (let x = 8; x < 12; x++) for (let z = 8; z < 12; z++) set(x, 4, z, "water");
  }, [body("p1", { x: 8, y: 4, z: 8 }, 200)]);
  const edit = (f: Fixture, frozen: boolean, seq: number): BlockPublication => {
    const { frozen: _, ...rest } = structuredClone(f.store.waterBody("p1")!);
    const applied = f.store.applyChange({ cells: [], wet: [], bodies: [frozen ? { ...rest, frozen: true } : rest], removedBodies: [], chunks: [], scenery: [] }, seq);
    return { kind: "edit", previous: f.store, ...applied };
  };
  const x = -4 + 9 * 0.5 + 0.25, z = -4 + 9 * 0.5 + 0.25;

  it("stands on the top water cell of a frozen body and on the bed again after the thaw", () => {
    const f = pond();
    expect(f.ground.supportBelow(x, 5, z)?.block.y).toBe(3); // open water: the bed
    const freeze = edit(f, true, 1);
    const iced = f.ground.update(freeze);
    const hit = iced.supportBelow(x, 5, z)!;
    expect(hit.block).toEqual({ x: 9, y: 4, z: 9 });
    expect(hit.topY).toBe(topOf(4));
    expect(iced.supportBelow(x, topOf(4) - 0.1, z)?.block.y).toBe(3); // a probe under the ice finds the bed
    expect(iced.supportBelow(-4 + 2 * 0.5, 5, z)?.block.y).toBe(3); // dry floor beside the pond is unchanged
    expect(iced.exterior(x, z)?.block.y).toBe(3); // exterior and solidAt still ignore ice
    expect(iced.solidAt({ x: 9, y: 4, z: 9 })).toBe(false);
    const thaw = edit({ ...f, store: freeze.store } as Fixture, false, 2);
    const open = iced.update({ ...thaw, previous: freeze.store });
    expect(open.supportBelow(x, 5, z)?.block.y).toBe(3);
  });

  it("does not stand on a hole in the ice", () => {
    const f = pond();
    const applied = f.store.applyChange({ cells: [], wet: [], bodies: [{ ...structuredClone(f.store.waterBody("p1")!), frozen: true, holes: [{ x: 9, y: 4, z: 9 }] }], removedBodies: [], chunks: [], scenery: [] }, 1);
    const iced = f.ground.update({ kind: "edit", previous: f.store, ...applied });
    expect(iced.supportBelow(x, 5, z)?.block.y).toBe(3);
    expect(iced.supportBelow(x + 0.5, 5, z)?.block).toEqual({ x: 10, y: 4, z: 9 });
  });
});
