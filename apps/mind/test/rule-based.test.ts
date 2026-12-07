import { validate } from "@symbios/contracts";
import { describe, expect, it } from "vitest";
import { RuleBasedMindProvider } from "../src/rule-based.ts";
import { request } from "./helpers.ts";

const provider = new RuleBasedMindProvider(() => 0);
const signal = new AbortController().signal;

describe("RuleBasedMindProvider", () => {
  it("walks to water when thirsty and drink is not yet available", async () => {
    const res = await provider.decide(request("rule-based-no-budget"));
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
