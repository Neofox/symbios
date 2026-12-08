// Smoke check run by scripts/smoke.sh against live processes. Validates the
// Go runtime's responses with the TypeScript validators (cross-language
// contract check) and exercises the mind over HTTP. Exits non-zero on failure.
import { readFile } from "node:fs/promises";
import { type DecisionRequest, parse, parseJSON, verifyFingerprints } from "@symbios/contracts";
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
const blockUrl = `${runtimeUrl}/v1/worlds/wld_island/blocks`;
const full = parse("BlockWorld", await (await fetch(blockUrl)).json());
verifyFingerprints(full);
check(full.fingerprint === first.blocks.fingerprint, `/blocks matches the snapshot fingerprint (${full.fingerprint})`);
const partial = parse("BlockWorld", await (await fetch(`${blockUrl}?chunks=0,1`)).json());
check(partial.chunks.map((c) => c.i).join(",") === "0,1", "/blocks?chunks=0,1 returns exactly chunks 0 and 1");
await new Promise((r) => setTimeout(r, 500));
const second = await observer.snapshot("wld_island");
check(second.tick > first.tick && second.epoch === first.epoch, `world advances (tick ${first.tick} -> ${second.tick}, same epoch)`);
const events = await observer.backfill("wld_island", 0);
check(events[0]?.payload.type === "world_started", `event backfill validates (${events.length} events, gapless)`);

// The runtime loaded scripts/examples/walk-to-oak.json at tick zero.
// Poll the durable history so a fast CI worker can also observe a finished walk.
const commandId = "cmd_00000000000000000000000001";
const statuses: string[] = [];
let cursor = 0;
const deadline = Date.now() + 10_000;
while (Date.now() < deadline) {
  for (const event of await observer.backfill("wld_island", cursor)) {
    cursor = event.seq;
    const action = event.payload;
    if (action.type !== "action_status_changed" || action.commandId !== commandId) continue;
    if (action.status === "failed" || action.status === "rejected" || action.status === "cancelled") {
      throw new Error(`smoke: oak walk ${action.status} at tick ${event.tick} (${action.reasonCode})`);
    }
    statuses.push(action.status);
  }
  if (statuses.includes("completed")) break;
  await new Promise((resolve) => setTimeout(resolve, 100));
}
check(statuses.join(",") === "accepted,running,completed", `scripted oak walk lifecycle (${statuses.join(" → ")})`);
const arrival = await observer.snapshot("wld_island");
const walker = arrival.entities.find((e) => e.id === "ent_000001");
const oak = arrival.entities.find((e) => e.id === "ent_000011");
check(walker && oak && !walker.activity, "walker is idle on arrival");
const { x, z } = walker.transform.position;
const installed = new URL("../../../assets/runtime/manifest.json", import.meta.url);
const catalog = parseJSON("AssetManifest", await readFile(installed, "utf8"));
const asset = catalog.assets.find((a) => a.assetId === oak.assetId);
check(asset, "oak footprint is in the catalog");
const manifest = parseJSON("WorldManifest", await readFile(new URL("../../../worlds/island/manifest.json", import.meta.url), "utf8"));
const { origin, blockMeters } = manifest.blocks.volume;
function edgeDistance(at: number, pivot: number, origin: number, blocks: number): number {
  const min = origin + Math.floor((pivot - origin) / blockMeters - blocks / 2 + 0.5) * blockMeters;
  return Math.max(0, min - at, at - (min + blocks * blockMeters));
}
const distance = Math.hypot(
  edgeDistance(x, oak.transform.position.x, origin.x, asset.footprint.width),
  edgeDistance(z, oak.transform.position.z, origin.z, asset.footprint.depth),
);
check(distance <= 1.5, `walker reaches the oak within the scripted radius (${distance.toFixed(3)} m)`);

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
