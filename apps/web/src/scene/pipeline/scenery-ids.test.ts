import { describe, expect, it } from "vitest";
import { assignSceneryIds, parseSceneryLedger, type PropKey, type SceneryLedger } from "./scenery-ids.ts";

const empty: SceneryLedger = { next: 1, ids: {} };
const bench: PropKey = { assetId: "prop.potting_bench", x: -5.75, z: 12.5 };
const pile: PropKey = { assetId: "prop.woodpile", x: -15.5, z: 14 };
const oak: PropKey = { assetId: "flora.oak_tree.large", x: 3, z: -7.0625 };
// Another asset at the oak's position is another key.
const stone: PropKey = { assetId: "prop.boulder_small", x: 3, z: -7.0625 };

describe("assignSceneryIds", () => {
  it("keeps every other id when one prop moves or is removed", () => {
    const first = assignSceneryIds([bench, pile, oak, stone], empty);
    expect(first.ids).toEqual(["scn_000001", "scn_000002", "scn_000003", "scn_000004"]);
    const issued = structuredClone(first.ledger);

    // The oak is removed.
    expect(assignSceneryIds([bench, pile, stone], first.ledger).ids).toEqual(["scn_000001", "scn_000002", "scn_000004"]);
    // The pile moves by 1/16 m: it is a new key, and only it gets a new id.
    const moved = { ...pile, x: pile.x + 0.0625 };
    expect(assignSceneryIds([bench, moved, oak, stone], first.ledger).ids).toEqual(["scn_000001", "scn_000005", "scn_000003", "scn_000004"]);
    // The source order does not matter.
    expect(assignSceneryIds([stone, oak, bench], first.ledger).ids).toEqual(["scn_000004", "scn_000003", "scn_000001"]);
    // The ledger passed in is left as it was.
    expect(first.ledger).toEqual(issued);
  });

  it("numbers a new prop above every id ever issued", () => {
    const first = assignSceneryIds([bench, pile, oak], empty);
    // The highest id, the oak's, is retired; the new props still number above it, in source order.
    const second = assignSceneryIds([stone, bench, { ...oak, z: 0 }, pile], first.ledger);
    expect(second.ids).toEqual(["scn_000004", "scn_000001", "scn_000005", "scn_000002"]);
    expect(second.ledger.next).toBe(6);
    // `next` decides, not the largest id the ledger holds.
    expect(assignSceneryIds([bench, oak], { next: 10, ids: { "prop.potting_bench@-5.75,12.5": 1 } })).toEqual({
      ids: ["scn_000001", "scn_000010"],
      ledger: { next: 11, ids: { "prop.potting_bench@-5.75,12.5": 1, "flora.oak_tree.large@3,-7.0625": 10 } },
    });
  });

  it("never reissues a retired id", () => {
    const first = assignSceneryIds([bench, pile, oak], empty);
    // The pile is removed: its key stays in the ledger, retired, through later exports.
    const second = assignSceneryIds([bench, oak, stone], first.ledger);
    const third = assignSceneryIds([bench, oak, stone, { ...pile, x: 0 }], second.ledger);
    expect(second.ledger.ids["prop.woodpile@-15.5,14"]).toBe(2);
    expect(third.ledger.ids["prop.woodpile@-15.5,14"]).toBe(2);
    expect([...second.ids, ...third.ids]).not.toContain("scn_000002");
    expect(third.ids).toEqual(["scn_000001", "scn_000003", "scn_000004", "scn_000005"]);
    // Only the retired key itself gets its id back: the same asset at the same position.
    expect(assignSceneryIds([pile], third.ledger).ids).toEqual(["scn_000002"]);
  });

  it("rejects two props with one key", () => {
    expect(() => assignSceneryIds([bench, pile, { ...bench }], empty)).toThrow(/prop\.potting_bench@-5\.75,12\.5/);
    // A known key repeated is refused too.
    const { ledger } = assignSceneryIds([bench], empty);
    expect(() => assignSceneryIds([bench, bench], ledger)).toThrow(/prop\.potting_bench@-5\.75,12\.5/);
  });
});

describe("parseSceneryLedger", () => {
  it("refuses a ledger that could reissue an id", () => {
    expect(parseSceneryLedger('{ "next": 3, "ids": { "a@0,0": 1, "b@0,0": 2 } }')).toEqual({ next: 3, ids: { "a@0,0": 1, "b@0,0": 2 } });
    expect(() => parseSceneryLedger('{ "next": 2, "ids": { "a@0,0": 1, "b@0,0": 2 } }')).toThrow(/b@0,0/);
    expect(() => parseSceneryLedger('{ "next": 3, "ids": { "a@0,0": 1, "b@0,0": 1 } }')).toThrow(/a@0,0.*b@0,0/);
    expect(() => parseSceneryLedger('{ "next": 3, "ids": { "a@0,0": 0 } }')).toThrow(/a@0,0/);
    expect(() => parseSceneryLedger('{ "ids": {} }')).toThrow(/next/);
  });
});
