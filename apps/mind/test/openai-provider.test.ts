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

  it("names scenery as gather's only target: Go refuses entity gathers", () => {
    expect(INSTRUCTIONS).toContain("  gather: sceneryId, optional maxQuantity (gathering from entities is refused for now). clear: sceneryId.\n");
    expect(INSTRUCTIONS).not.toMatch(/gather: [^\n]*targetEntityId/);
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
  d.actions = [{ ...d.actions[0]!, kind: "place", itemType: "cabin", rotation: 2, cell }];
  expect(fromDraft(parse("DecisionDraft", d)).actions[0]).toEqual({ kind: "place", itemType: "cabin", rotation: 2, cell });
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
