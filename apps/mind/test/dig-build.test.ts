import { type BlockPos, type DecisionDraft, type DraftAction, validate } from "@symbios/contracts";
import { DecisionProposalFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { cellCentre, sameCell } from "../src/blocks.ts";
import { OpenAIMindProvider } from "../src/openai/provider.ts";
import { buildInput, estimateInputTokens, INSTRUCTIONS } from "../src/openai/prompt.ts";
import { strictDraftSchema } from "../src/openai/schema.ts";
import { budgeted, MockClient, NOW, observation, ok, writeFixture } from "./helpers.ts";

/** stagedDig and stagedBuild from internal/runtime's staged island (Task 6). */
const DIG: BlockPos = { x: 290, y: 25, z: 241 };
const BUILD: BlockPos = { x: 288, y: 25, z: 240 };

const NONE: Omit<DraftAction, "kind"> = {
  targetEntityId: null,
  sceneryId: null,
  position: null,
  cell: null,
  itemType: null,
  recipeId: null,
  durationMillis: null,
  rotation: null,
  maxQuantity: null,
};

describe("blocks", () => {
  it("places a cell's centre where Go's observation stands the creature", () => {
    const obs = observation("dig-and-build");
    // Feet at (16.25, 4.5, -7.25): the centre of the feet cell is a quarter block above.
    expect(obs.self.transform.position).toEqual({ x: 16.25, y: 4.5, z: -7.25 });
    expect(cellCentre(obs.blocks, obs.blocks.cell)).toEqual({ x: 16.25, y: 4.75, z: -7.25 });
    expect(sameCell(obs.blocks.cell, { x: 288, y: 25, z: 241 })).toBe(true);
    expect(sameCell(obs.blocks.cell, { x: 288, y: 24, z: 241 })).toBe(false);
  });
});

describe("mocked inference digs and builds", () => {
  it("a mocked model's dig-then-build draft becomes the committed proposal", async () => {
    const req = budgeted((r) => {
      r.observation = observation("dig-and-build");
      // The blocks and scenery channels can push the island observation past the
      // 12,000 default grant, so this request grants 24,000 input tokens.
      r.budget!.maxInputTokensPerAttempt = 24_000;
    });
    expect(estimateInputTokens(INSTRUCTIONS, buildInput(req), strictDraftSchema())).toBeLessThanOrEqual(24_000);
    // Hop 3 of the gate: the cell the model digs is one Go listed as stone within reach.
    expect(req.observation.blocks.nearby).toContainEqual({ b: DIG, material: "stone" });

    const d: DecisionDraft = {
      rationale: "Stone lies within reach: dig it, then set it down beside me to start a wall.",
      actions: [
        { ...NONE, kind: "dig", cell: DIG },
        { ...NONE, kind: "build_block", itemType: "block.stone", cell: BUILD },
      ],
      goalChanges: [],
      memoryWrites: [],
      journalEntry: null,
      proposedName: null,
    };
    const client = new MockClient(ok(JSON.stringify(d)));
    const res = await new OpenAIMindProvider({ client, now: () => NOW }).decide(req, new AbortController().signal);

    expect(client.calls).toHaveLength(1);
    expect(client.calls[0]!.req.input).toContain('"nearby"');
    const v = validate("DecisionResult", res);
    if (!v.ok) throw new Error(JSON.stringify(v.issues));
    if (res.outcome !== "proposal") throw new Error(`outcome ${res.outcome}`);
    expect(res.actions).toEqual([
      { kind: "dig", cell: DIG },
      { kind: "build_block", itemType: "block.stone", cell: BUILD },
    ]);
    if (!writeFixture("DecisionProposal/dig-and-build.json", res)) {
      expect(res).toStrictEqual(DecisionProposalFixtures["dig-and-build"]);
    }
  });
});
