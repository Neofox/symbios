import { readFileSync } from "node:fs";
import { fromDraft } from "../src/openai/draft.ts";
import { DraftActionKindValues, parse, validate } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import { ResponsesError } from "../src/openai/client.ts";
import { OpenAIMindProvider } from "../src/openai/provider.ts";
import { estimateInputTokens, buildInput, INSTRUCTIONS } from "../src/openai/prompt.ts";
import { keywordsOf, STRICT_KEYWORDS, strictDraftSchema } from "../src/openai/schema.ts";
import { MindRouter } from "../src/provider.ts";
import { RuleBasedMindProvider } from "../src/rule-based.ts";
import { budgeted, draft, MockClient, NOW, ok, request, USAGE } from "./helpers.ts";

const signal = new AbortController().signal;
const make = (client: MockClient) => new OpenAIMindProvider({ client, now: () => NOW });

function expectValid(res: unknown) {
  const v = validate("DecisionResult", res);
  if (!v.ok) throw new Error(JSON.stringify(v.issues));
}

describe("strict output schema", () => {
  const schema = strictDraftSchema();
  it("uses only supported keywords and no annotations", () => {
    const used = keywordsOf(schema);
    expect([...used].filter((k) => !STRICT_KEYWORDS.has(k))).toEqual([]);
    for (const k of ["$id", "$schema", "title", "$comment"]) expect(used.has(k)).toBe(false);
    expect(JSON.stringify(schema)).not.toContain("symbios.invalid");
  });
  it("closes every object and requires every property", () => {
    const walk = (n: unknown): void => {
      if (Array.isArray(n)) return n.forEach(walk);
      if (n === null || typeof n !== "object") return;
      const o = n as Record<string, unknown>;
      if (o.type === "object") {
        expect(o.additionalProperties).toBe(false);
        expect([...(o.required as string[])].sort()).toEqual(Object.keys(o.properties as object).sort());
      }
      Object.values(o).forEach(walk);
    };
    walk(schema);
    expect(schema.type).toBe("object");
  });
});

describe("instructions", () => {
  it("INSTRUCTIONS name every draft kind", () => {
    expect(DraftActionKindValues.filter((k) => !new RegExp(`\\b${k}\\b`).test(INSTRUCTIONS))).toEqual([]);
  });

  it("asks for a product from the targeted scenery", () => {
    expect(INSTRUCTIONS).toMatch(/gather: sceneryId .*itemType.*products/);
    expect(INSTRUCTIONS).not.toMatch(/gather: [^\n]*targetEntityId/);
  });

  // Final fix F4: each clause names only what Go accepts (internal/world/edit.go).
  it("dig never names the block the creature stands on: Go refuses it would_unsupport", () => {
    expect(INSTRUCTIONS).toContain("  dig: cell of a block from observation.blocks.nearby, except the block you stand on (one below blocks.cell).");
  });

  it("build_block keeps out of the creature's body: Go refuses it placement_blocked", () => {
    expect(INSTRUCTIONS).toContain(
      " build_block: itemType from observation.blocks.placeable, or a block an earlier action in this decision yields, and an empty cell beside a solid block, within reach, but not blocks.cell or the three cells above it (your body is there).\n",
    );
  });

  it("states the reach of dig, build_block, gather and clear as Go measures it", () => {
    expect(INSTRUCTIONS).toContain(
      "  reach: dig, build_block, gather and clear act within 2.5 m of self.transform.position, measured to the block's centre for dig and build_block, and to the nearest point of the prop for gather and clear.\n",
    );
    // The island's action definitions hold the same range for all four.
    const manifest = JSON.parse(readFileSync(new URL("../../../worlds/island/manifest.json", import.meta.url), "utf8")) as { actions: { kind: string; rangeMeters: number }[] };
    const ranges = Object.fromEntries(manifest.actions.filter((a) => ["dig", "build_block", "gather", "clear"].includes(a.kind)).map((a) => [a.kind, a.rangeMeters]));
    expect(ranges).toEqual({ dig: 2.5, build_block: 2.5, gather: 2.5, clear: 2.5 });
  });

  it("craft names no station: Go refuses any station not_permitted", () => {
    expect(INSTRUCTIONS).toContain(" craft: recipeId. ");
    expect(INSTRUCTIONS).not.toMatch(/craft: [^\n]*targetEntityId/);
    expect(INSTRUCTIONS).not.toContain("station");
  });

  it("a cell is absolute, and for place and plant its y is the layer the item stands in", () => {
    expect(INSTRUCTIONS).toContain(
      "  cell: absolute block indices {x, y, z}; a cell's centre in metres is blocks.origin + blocks.blockMeters × (cell + 0.5). blocks.cell is the cell you stand in. For place and plant, y is the layer the item stands in.\n",
    );
  });

  it("the budgeted fixture stays within its grant", () => {
    expect(estimateInputTokens(INSTRUCTIONS, buildInput(budgeted()), strictDraftSchema())).toBeLessThanOrEqual(12_000);
  });
});

describe("OpenAIMindProvider", () => {
  it("obeys the grant and maps a valid draft to a proposal", async () => {
    const client = new MockClient(ok(JSON.stringify(draft())));
    const req = budgeted();
    const res = await make(client).decide(req, signal);
    expectValid(res);
    expect(res.outcome).toBe("proposal");
    if (res.outcome !== "proposal") return;
    expect(res.provider).toBe("openai");
    expect(res.model).toBe(req.budget!.model);
    expect(res.usage.attempts).toEqual([
      { attempt: 1, model: req.budget!.model, providerRequestId: "req_provider_1", status: "completed", usageReported: true, ...USAGE, latencyMillis: 0 },
    ]);
    const sent = client.calls[0]!;
    expect(sent.req.model).toBe(req.budget!.model);
    expect(sent.req.maxOutputTokens).toBe(req.budget!.maxOutputTokensPerAttempt);
    expect(sent.req.reasoningEffort).toBe(req.budget!.reasoningEffort);
    expect(sent.timeoutMillis).toBe(30_000 - 250);
  });

  it("keeps whole Unicode code points at the contract limits", async () => {
    const rationale = "a".repeat(499) + "🌱";
    const requestId = "b".repeat(127) + "🌱";
    const reply = ok(JSON.stringify({ ...draft(), rationale: rationale + "more" }));
    const client = new MockClient({ ...reply, requestId: requestId + "more" });
    const proposal = await make(client).decide(budgeted(), signal);
    expectValid(proposal);
    expect(proposal).toMatchObject({ outcome: "proposal", rationale });
    expect(proposal.usage.attempts[0]?.providerRequestId).toBe(requestId);

    const error = new ResponsesError("client", rationale + "more");
    const failed = await make(new MockClient(error)).decide(budgeted(), signal);
    expectValid(failed);
    expect(failed).toMatchObject({ outcome: "failure", message: rationale });
  });

  it("retries invalid output within maxAttempts and reports both attempts", async () => {
    const client = new MockClient(ok("{not json"), ok(JSON.stringify(draft())));
    const res = await make(client).decide(budgeted(), signal);
    expectValid(res);
    expect(res.outcome).toBe("proposal");
    expect(res.usage.attempts.map((a) => a.status)).toEqual(["invalid_output", "completed"]);
  });

  it("fails with invalid_output after exhausting attempts", async () => {
    const bad = draft();
    bad.actions = [{ ...bad.actions[0]!, kind: "drink", targetEntityId: null }];
    const client = new MockClient(ok(JSON.stringify(bad)), ok(JSON.stringify(bad)));
    const res = await make(client).decide(budgeted(), signal);
    expectValid(res);
    expect(res.outcome === "failure" && res.code).toBe("invalid_output");
    expect(res.usage.attempts).toHaveLength(2);
    expect(client.calls).toHaveLength(2);
  });

  it("reports refusals and incomplete responses without retrying", async () => {
    const refused = await make(new MockClient({ ...ok(""), refusal: "no" })).decide(budgeted(), signal);
    expectValid(refused);
    expect(refused.outcome === "failure" && refused.code).toBe("refused");
    expect(refused.usage.attempts[0]).toMatchObject({ status: "refused", usageReported: true });

    const cut = await make(new MockClient({ ...ok("{"), status: "incomplete", incompleteReason: "max_output_tokens" })).decide(budgeted(), signal);
    expectValid(cut);
    expect(cut.outcome === "failure" && cut.code).toBe("incomplete");
    expect(cut.usage.attempts).toHaveLength(1);
  });

  it("marks timeouts as unreported usage so the ledger charges the upper bound", async () => {
    const res = await make(new MockClient(new ResponsesError("timeout", "timed out"))).decide(budgeted(), signal);
    expectValid(res);
    expect(res.outcome === "failure" && res.code).toBe("timeout");
    expect(res.usage.attempts).toEqual([
      expect.objectContaining({ status: "timeout", usageReported: false, inputTokens: 0, outputTokens: 0 }),
    ]);
  });

  it("retries transient server errors but not rate limits", async () => {
    const server = await make(new MockClient(new ResponsesError("server", "500"), ok(JSON.stringify(draft())))).decide(budgeted(), signal);
    expect(server.outcome).toBe("proposal");
    const limited = new MockClient(new ResponsesError("rate_limited", "429"));
    const res = await make(limited).decide(budgeted(), signal);
    expect(res.outcome === "failure" && res.code).toBe("rate_limited");
    expect(limited.calls).toHaveLength(1);
  });

  it("makes no call past the deadline or over the input cap", async () => {
    const late = new MockClient();
    const res = await make(late).decide(budgeted((r) => (r.deadlineUnixMillis = NOW + 100)), signal);
    expectValid(res);
    expect(res.outcome === "failure" && res.code).toBe("deadline_exceeded");
    expect(res.usage.attempts).toEqual([]);

    const small = new MockClient();
    const capped = await make(small).decide(budgeted((r) => (r.budget!.maxInputTokensPerAttempt = 100)), signal);
    expect(capped.outcome === "failure" && capped.code).toBe("no_budget");
    expect(small.calls).toHaveLength(0);
  });

  it("estimates input tokens as an upper bound (bytes plus overhead)", () => {
    const req = budgeted();
    const n = estimateInputTokens(INSTRUCTIONS, buildInput(req), strictDraftSchema());
    expect(n).toBeGreaterThan(new TextEncoder().encode(buildInput(req)).length);
  });
});

describe("MindRouter", () => {
  it("uses rules without a budget and inference with one", async () => {
    const client = new MockClient(ok(JSON.stringify(draft())));
    const router = new MindRouter(new RuleBasedMindProvider(() => 0), make(client));
    expect((await router.decide(request("rule-based-no-budget"), signal)).provider).toBe("rule_based");
    expect((await router.decide(budgeted(), signal)).provider).toBe("openai");
    expect((await new MindRouter(new RuleBasedMindProvider()).decide(budgeted(), signal)).provider).toBe("rule_based");
  });
});

it("maps a placement draft at its stated block layer", () => {
  const d = draft();
  const cell = { x: 232, y: 18, z: 272 };
  d.actions = [{ ...d.actions[0]!, kind: "place", itemType: "furniture.table", rotation: 2, cell }];
  expect(fromDraft(parse("DecisionDraft", d)).actions[0]).toEqual({ kind: "place", itemType: "furniture.table", rotation: 2, cell });
});

it("maps dig, build_block, clear and scenery gather drafts", async () => {
  const d = draft();
  const base = { ...d.actions[0]!, targetEntityId: null, sceneryId: null, position: null, cell: null, itemType: null };
  const cell = { x: 257, y: 17, z: 261 };
  d.actions = [
    { ...base, kind: "dig", cell },
    { ...base, kind: "build_block", itemType: "block.stone", cell },
    { ...base, kind: "clear", sceneryId: "scn_000042" },
    { ...base, kind: "gather", sceneryId: "scn_000042" },
  ];
  expect(fromDraft(parse("DecisionDraft", d)).actions).toEqual([
    { kind: "dig", cell },
    { kind: "build_block", itemType: "block.stone", cell },
    { kind: "clear", sceneryId: "scn_000042" },
    { kind: "gather", sceneryId: "scn_000042" },
  ]);
  const both = draft();
  both.actions = [{ ...base, kind: "gather", sceneryId: "scn_000042", targetEntityId: "ent_000010" }];
  expect(() => fromDraft(parse("DecisionDraft", both))).toThrow(/exactly one of targetEntityId\/sceneryId/);
  const client = new MockClient(ok(JSON.stringify(both)), ok(JSON.stringify(both)));
  const res = await make(client).decide(budgeted(), signal);
  expectValid(res);
  expect(res.outcome === "failure" && res.code).toBe("invalid_output");
});

describe("gather proposals", () => {
  async function gather(itemType: string | null, id = "scn_000042") {
    const req = budgeted((r) => {
      r.budget!.maxAttempts = 1;
      r.observation.availableActions = [{ kind: "gather", targetEntityIds: [] }];
      r.observation.scenery = [{
        id: "scn_000042", kind: "flora.apple", position: r.observation.self.transform.position,
        gatherable: true, clearable: true, stage: "fruiting",
        products: [
          { itemType: "food.apple", fill: "full" },
          { itemType: "material.sap", fill: "partial" },
          { itemType: "seed.apple", fill: "empty" },
        ],
      }];
      const prop = { kind: "scenery.quarry", position: r.observation.self.transform.position, clearable: false };
      r.observation.scenery.push(
        { ...prop, id: "scn_000043", gatherable: true },
        { ...prop, id: "scn_000044", gatherable: false },
      );
    });
    const d = draft();
    const target = id.startsWith("ent_") ? { targetEntityId: id, sceneryId: null } : { targetEntityId: null, sceneryId: id };
    d.actions = [{ ...d.actions[0]!, kind: "gather", ...target, position: null, itemType, maxQuantity: 2 }];
    const result = await make(new MockClient(ok(JSON.stringify(d)))).decide(parse("DecisionRequest", req), signal);
    expectValid(result);
    return result;
  }

  it("keeps the selected product and quantity instead of substituting the first product", async () => {
    const result = await gather("material.sap");
    expect(result.outcome === "proposal" && result.actions).toEqual([
      { kind: "gather", sceneryId: "scn_000042", itemType: "material.sap", maxQuantity: 2 },
    ]);
  });

  it.each([null, "seed.apple", "food.berry"])("rejects a missing or unavailable selection %s", async (itemType) => {
    const result = await gather(itemType);
    expect(result.outcome === "failure" && result.code).toBe("invalid_output");
  });

  it("allows a gatherable prop without a product selector", async () => {
    const result = await gather(null, "scn_000043");
    expect(result.outcome === "proposal" && result.actions).toEqual([
      { kind: "gather", sceneryId: "scn_000043", maxQuantity: 2 },
    ]);
  });

  it.each(["scn_000044", "scn_000045", "ent_000010"])("rejects an unavailable gather target %s", async (id) => {
    const result = await gather(null, id);
    expect(result).toMatchObject({ outcome: "failure", code: "invalid_output", usage: { attempts: [{ status: "invalid_output" }] } });
  });
});
