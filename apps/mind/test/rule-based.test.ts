import { type BlockPos, type DecisionRequest, type Observation, validate } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import { sameCell } from "../src/blocks.ts";
import { RuleBasedMindProvider } from "../src/rule-based.ts";
import { digAndBuild, request, SATISFIED } from "./helpers.ts";

const provider = new RuleBasedMindProvider(() => 0);
const signal = new AbortController().signal;

describe("RuleBasedMindProvider", () => {
  it("walks to water when thirsty and drink is not yet available", async () => {
    // The fixture does not offer drink; a listed kind with no targets allows the walk.
    const res = await provider.decide(
      request("rule-based-no-budget", (r) => {
        r.observation.availableActions.push({ kind: "drink", targetEntityIds: [] });
      }),
    );
    expect(validate("DecisionResult", res).ok).toBe(true);
    expect(res.actions).toEqual([
      { kind: "move_to", targetEntityId: "ent_000014", arriveWithinMeters: 1 },
      { kind: "drink", targetEntityId: "ent_000014" },
    ]);
    expect(res.usage.attempts).toEqual([]);
  });

  it("drinks directly when the runtime offers it", async () => {
    const res = await provider.decide(
      request("rule-based-no-budget", (r) => {
        r.observation.availableActions.push({ kind: "drink", targetEntityIds: ["ent_000014"] });
      }),
    );
    expect(res.actions).toEqual([{ kind: "drink", targetEntityId: "ent_000014" }]);
  });

  it("eats from inventory when hungry", async () => {
    const res = await provider.decide(
      request("rule-based-no-budget", (r) => {
        r.observation.self.body.needs = { satiety: 0.1, hydration: 0.9, energy: 0.9, health: 1 };
      }),
    );
    expect(res.actions).toEqual([{ kind: "eat", itemType: "food.berry" }]);
  });

  it("waits when nothing is urgent, and is deterministic", async () => {
    const r = request("rule-based-no-budget", (r) => {
      r.observation.self.body.needs = { satiety: 0.9, hydration: 0.9, energy: 0.9, health: 1 };
    });
    const a = await provider.decide(r);
    const b = await provider.decide(r);
    expect(a.actions).toEqual([{ kind: "wait", durationMillis: 5000 }]);
    expect(b).toEqual(a);
    void signal;
  });
});

/** The creature in Go's dig-and-build observation stands in (288, 25, 241), at (16.25, 4.5, -7.25). */
const FEET: BlockPos = { x: 288, y: 25, z: 241 };
const SUPPORT: BlockPos = { x: 288, y: 24, z: 241 };
const at = (dx: number, dz: number) => ({ x: 16.25 + dx, y: 4.5, z: -7.25 + dz });

async function decide(req: DecisionRequest) {
  const res = await provider.decide(req);
  const v = validate("DecisionResult", res);
  if (!v.ok) throw new Error(JSON.stringify(v.issues));
  return res.actions;
}

function satisfied(patch: (o: Observation) => void = () => {}) {
  return digAndBuild((o) => {
    o.self.body.needs = { ...SATISFIED };
    patch(o);
  });
}

describe("RuleBasedMindProvider works blocks and scenery", () => {
  it("builds a carried placeable block beside itself", async () => {
    // North (288, 25, 240) is solid and east has no floor, so south is the first free cell on a solid floor.
    const actions = await decide(
      satisfied((o) => {
        o.blocks.placeable = ["block.cobble"];
        o.blocks.nearby = [
          { b: SUPPORT, material: "grass" },
          { b: { x: 288, y: 25, z: 240 }, material: "stone" },
          { b: { x: 288, y: 24, z: 240 }, material: "grass" },
          { b: { x: 288, y: 24, z: 242 }, material: "grass" },
          { b: { x: 287, y: 24, z: 241 }, material: "grass" },
        ];
      }),
    );
    expect(actions).toEqual([{ kind: "build_block", itemType: "block.cobble", cell: { x: 288, y: 25, z: 242 } }]);
  });

  it("gathers reachable gatherable scenery before digging", async () => {
    const actions = await decide(
      satisfied((o) => {
        o.scenery = [
          { id: "scn_000900", kind: "scenery.shrub", position: at(0, 1), clearable: true, gatherable: false },
          { id: "scn_000903", kind: "scenery.shrub", position: at(2, 0), clearable: true, gatherable: true },
          { id: "scn_000902", kind: "scenery.shrub", position: at(-1.5, 0), clearable: true, gatherable: true },
          { id: "scn_000901", kind: "scenery.shrub", position: at(0, -3), clearable: true, gatherable: true },
        ];
      }),
    );
    expect(actions).toEqual([{ kind: "gather", sceneryId: "scn_000902" }]);
  });

  it("chooses a visible nonempty product even when only one is offered", async () => {
    const actions = await decide(
      satisfied((o) => {
        const plant = { kind: "flora.apple", clearable: true, gatherable: true, stage: "fruiting" } as const;
        o.scenery = [
          { ...plant, id: "scn_000901", position: at(0, 1), products: [{ itemType: "food.apple", fill: "empty" }] },
          { ...plant, id: "scn_000902", position: at(0, 2), products: [{ itemType: "material.sap", fill: "partial" }] },
        ];
      }),
    );
    expect(actions).toEqual([{ kind: "gather", sceneryId: "scn_000902", itemType: "material.sap" }]);
  });

  it("breaks equal-distance ties by numeric scenery ID after six digits", async () => {
    const actions = await decide(satisfied((o) => {
      const plant = { kind: "flora.apple", clearable: true, gatherable: true, stage: "fruiting" } as const;
      o.scenery = [
        { ...plant, id: "scn_1000000", position: at(1, 0), products: [{ itemType: "food.apple", fill: "full" }] },
        { ...plant, id: "scn_999999", position: at(-1, 0), products: [{ itemType: "material.sap", fill: "partial" }] },
      ];
    }));
    expect(actions).toEqual([{ kind: "gather", sceneryId: "scn_999999", itemType: "material.sap" }]);
  });

  it("digs the nearest reachable diggable block that is not its own support", async () => {
    const stone = { x: 290, y: 25, z: 241 };
    const actions = await decide(
      satisfied((o) => {
        // cobble is not in blocks.nearest, so it is not diggable here.
        o.blocks.nearby = [
          { b: SUPPORT, material: "grass" },
          { b: { x: 289, y: 25, z: 241 }, material: "cobble" },
          { b: stone, material: "stone" },
          { b: { x: 288, y: 24, z: 240 }, material: "grass" },
        ];
      }),
    );
    expect(actions).toEqual([{ kind: "dig", cell: stone }]);
  });

  it("clears reachable clearable scenery when nothing else is in reach", async () => {
    const actions = await decide(
      satisfied((o) => {
        o.blocks.nearby = [{ b: SUPPORT, material: "grass" }];
        o.scenery = [
          { id: "scn_000905", kind: "scenery.tree", position: at(0, 3), clearable: true, gatherable: true },
          { id: "scn_000904", kind: "scenery.boulder_small", position: at(-2, 0), clearable: true, gatherable: false },
          { id: "scn_000906", kind: "scenery.landmark", position: at(1, 0), clearable: false, gatherable: false },
        ];
      }),
    );
    expect(actions).toEqual([{ kind: "clear", sceneryId: "scn_000904" }]);
  });

  it("moves to the top of the first block in the nearest-material list", async () => {
    const actions = await decide(
      satisfied((o) => {
        o.blocks.nearby = [];
        o.blocks.nearest = o.blocks.nearest.filter((m) => m.material !== "grass");
        expect(o.blocks.nearest[0]).toEqual({ material: "dirt", b: { x: 287, y: 21, z: 246 } });
      }),
    );
    // The dirt block's top face is at origin + 0.5 × (287.5, 22, 246.5).
    expect(actions).toEqual([{ kind: "move_to", position: { x: 15.75, y: 3, z: -4.75 }, arriveWithinMeters: 2 }]);
  });

  it("never moves toward its own support", async () => {
    const actions = await decide(
      satisfied((o) => {
        o.blocks.nearby = [{ b: SUPPORT, material: "grass" }];
        // The observation lists dirt first; without it the support leads.
        o.blocks.nearest = o.blocks.nearest.filter((m) => m.material !== "dirt");
        expect(o.blocks.nearest[0]).toEqual({ material: "grass", b: SUPPORT });
      }),
    );
    // The next entry, the gravel block, has its top face at origin + 0.5 × (288.5, 27, 225.5).
    expect(actions).toEqual([{ kind: "move_to", position: { x: 16.25, y: 5.5, z: -15.25 }, arriveWithinMeters: 2 }]);
  });

  it("needs come first", async () => {
    const actions = await decide(
      digAndBuild((o) => {
        o.availableActions.push({ kind: "drink", targetEntityIds: [] });
      }),
    );
    expect(actions).toEqual([
      { kind: "move_to", targetEntityId: "ent_000014", arriveWithinMeters: 1 },
      { kind: "drink", targetEntityId: "ent_000014" },
    ]);
  });

  it("digs from the dig-and-build observation and builds once it carries stone", async () => {
    const dig = await decide(satisfied());
    expect(dig).toEqual([{ kind: "dig", cell: { x: 288, y: 24, z: 240 } }]);
    const build = await decide(satisfied((o) => (o.blocks.placeable = ["block.stone"])));
    // North is -Z (ADR 0003): stagedBuild, the free cell north of the creature's feet.
    expect(build).toEqual([{ kind: "build_block", itemType: "block.stone", cell: { x: 288, y: 25, z: 240 } }]);
  });

  it("skips a build cell that holds a prop or entity, or sits on a prop's pivot", async () => {
    // North (288, 25, 240) is the first free cell (test 7); its centre is (16.25, 4.75, -7.75).
    const north = { x: 16.25, y: 4.5, z: -7.75 };
    const east = { kind: "build_block", itemType: "block.stone", cell: { x: 289, y: 25, z: 241 } };
    const prop = { id: "scn_000907", kind: "scenery.shrub", clearable: true, gatherable: false } as const;
    const carrying = (o: Observation) => (o.blocks.placeable = ["block.stone"]);
    expect(await decide(satisfied((o) => (carrying(o), o.scenery.push({ ...prop, position: north }))))).toEqual([east]);
    // A pivot one layer down, in (288, 24, 240): the prop's body reaches into the north cell.
    const below = { ...north, y: 4 };
    expect(await decide(satisfied((o) => (carrying(o), o.scenery.push({ ...prop, position: below }))))).toEqual([east]);
    const visitor = { ...structuredClone(digAndBuild().observation.visibleEntities[0]!), entityId: "ent_000030", position: north };
    expect(await decide(satisfied((o) => (carrying(o), o.visibleEntities.push(visitor))))).toEqual([east]);
  });

  it("skips a dig of a block that a prop or entity stands on", async () => {
    // (288, 24, 240) is the first diggable entry (test 7); the next is (289, 24, 241).
    const onIt = { x: 16.25, y: 4.5, z: -7.75 };
    const next = [{ kind: "dig", cell: { x: 289, y: 24, z: 241 } }];
    const visitor = { ...structuredClone(digAndBuild().observation.visibleEntities[0]!), entityId: "ent_000030", position: onIt };
    expect(await decide(satisfied((o) => o.visibleEntities.push(visitor)))).toEqual(next);
    const prop = { id: "scn_000907", kind: "scenery.shrub", position: onIt, clearable: true, gatherable: false };
    expect(await decide(satisfied((o) => o.scenery.push(prop)))).toEqual(next);
  });

  it("skips a need whose kind is not offered and digs on the unmodified observation", async () => {
    const req = digAndBuild();
    expect(req.observation.self.body.needs.hydration).toBeLessThan(0.35);
    expect(req.observation.availableActions.map((a) => a.kind)).not.toContain("drink");
    const actions = await decide(req);
    expect(actions).toHaveLength(1);
    const dig = actions[0]!;
    if (dig.kind !== "dig") throw new Error(`planned ${dig.kind}, want dig`);
    expect(req.observation.blocks.nearby.some((n) => sameCell(n.b, dig.cell))).toBe(true);
    expect(sameCell(dig.cell, { ...FEET, y: FEET.y - 1 })).toBe(false);
  });

  it("proposes only kinds the observation offers", async () => {
    const noBuild = await decide(
      satisfied((o) => {
        o.blocks.placeable = ["block.stone"];
        o.availableActions = o.availableActions.filter((a) => a.kind !== "build_block");
      }),
    );
    expect(noBuild).toEqual([{ kind: "dig", cell: { x: 288, y: 24, z: 240 } }]);
    // The smoke's request offers neither drink nor any work: it waits.
    expect(await decide(request("rule-based-no-budget"))).toEqual([{ kind: "wait", durationMillis: 5000 }]);
    // Nothing offered at all: an empty plan keeps the current activity.
    expect(await decide(satisfied((o) => (o.availableActions = [])))).toEqual([]);
  });
});
