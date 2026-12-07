// Smoke check run by scripts/smoke.sh against live processes. Validates the
// Go runtime's responses with the TypeScript validators (cross-language
// contract check) and exercises the mind over HTTP. Exits non-zero on failure.
import { type DecisionRequest, parse } from "@symbios/contracts";
import { DecisionRequestFixtures } from "@symbios/contracts/fixtures";
import { ObserverClient } from "../src/observer.ts";

const runtimeUrl = process.env.SMOKE_RUNTIME_URL!;
const mindUrl = process.env.SMOKE_MIND_URL!;
const adminToken = process.env.SMOKE_ADMIN_TOKEN!;
const mindToken = process.env.SMOKE_MIND_TOKEN!;

function check(cond: unknown, msg: string): asserts cond {
  if (!cond) throw new Error(`smoke: ${msg}`);
  console.log(`  ok  ${msg}`);
}

const observer = new ObserverClient(runtimeUrl);
const first = await observer.snapshot("wld_island");
check(first.entities.length > 0, `snapshot validates (tick ${first.tick}, ${first.entities.length} entities)`);
await new Promise((r) => setTimeout(r, 500));
const second = await observer.snapshot("wld_island");
check(second.tick > first.tick && second.epoch === first.epoch, `world advances (tick ${first.tick} -> ${second.tick}, same epoch)`);
const events = await observer.backfill("wld_island", 0);
check(events[0]?.payload.type === "world_started", `event backfill validates (${events.length} events, gapless)`);

const unauth = await fetch(`${runtimeUrl}/v1/admin/budget`);
check(unauth.status === 401, "admin endpoint rejects a missing token");
const budget = parse(
  "BudgetStatus",
  await (await fetch(`${runtimeUrl}/v1/admin/budget`, { headers: { authorization: `Bearer ${adminToken}` } })).json(),
);
check(budget.monthlyAllowanceMicrodollars === 100_000_000 && !budget.pricingVerified, "budget status validates ($100 allowance, pricing unverified)");

const req = structuredClone(DecisionRequestFixtures["rule-based-no-budget"]!) as DecisionRequest;
req.deadlineUnixMillis = Date.now() + 10_000;
const res = await fetch(`${mindUrl}/v1/decisions`, {
  method: "POST",
  headers: { "content-type": "application/json", authorization: `Bearer ${mindToken}` },
  body: JSON.stringify(req),
});
const result = parse("DecisionResult", await res.json());
check(
  result.outcome === "proposal" && result.provider === "rule_based" && result.actions.length > 0,
  `mind returns a valid rule-based proposal (${result.outcome === "proposal" ? result.actions.map((a) => a.kind).join(", ") : result.code})`,
);
console.log("smoke: TypeScript checks passed");
