// Smoke check run by scripts/smoke.sh against live processes. Validates the
// Go runtime's responses with the TypeScript validators (cross-language
// contract check) and exercises the mind over HTTP. Exits non-zero on failure.
import { readFile } from "node:fs/promises";
import { type DecisionRequest, parse, verifyFingerprints } from "@symbios/contracts";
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

// --breach: the runtime runs scripts/examples/breach.json (plan 5, Task 12) instead; only the
// breach is checked, and the mind and admin checks below are skipped.
if (process.argv.includes("--breach")) {
  await breachCheck();
  console.log("smoke: breach checks passed");
  process.exit(0);
}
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

// The runtime runs scripts/examples/dig-and-build.json from tick zero: the oak walk, then the
// quarry, a dig, cobble, a cleared tree, planks and a 2 x 2 wall, each command once the one
// before it completed. Poll the durable history, so a fast CI worker can also observe a finished
// script.
const scriptFile = new URL("../../../scripts/examples/dig-and-build.json", import.meta.url);
const script = (JSON.parse(await readFile(scriptFile, "utf8")) as unknown[]).map((c) => parse("ActionCommand", c));
const oakWalk = "cmd_00000000000000000000000001";
check(script[0]?.commandId === oakWalk && script[0].action.kind === "move_to", `script opens with the oak walk (${script.length} commands)`);
const statuses = new Map<string, string[]>(script.map((c) => [c.commandId, []]));
const causes = new Map<string, number>();
let lastEdit = 0;
let cursor = 0;
const started = Date.now();
const deadline = started + 120_000;
const done = () => [...statuses.values()].every((s) => s.includes("completed"));
while (Date.now() < deadline && !done()) {
  for (const event of await observer.backfill("wld_island", cursor)) {
    cursor = event.seq;
    const payload = event.payload;
    if (payload.type === "blocks_changed") {
      causes.set(payload.cause, (causes.get(payload.cause) ?? 0) + 1);
      lastEdit = event.seq;
    }
    if (payload.type !== "action_status_changed" || !statuses.has(payload.commandId)) continue;
    if (payload.status === "failed" || payload.status === "rejected" || payload.status === "cancelled") {
      throw new Error(`smoke: ${payload.commandId} (${payload.kind}) ${payload.status} at tick ${event.tick} (${payload.reasonCode})`);
    }
    statuses.get(payload.commandId)!.push(payload.status);
  }
  if (!done()) await new Promise((resolve) => setTimeout(resolve, 100));
}
const seconds = ((Date.now() - started) / 1000).toFixed(1);
check(statuses.get(oakWalk)!.join(",") === "accepted,running,completed", `scripted oak walk lifecycle (${statuses.get(oakWalk)!.join(" → ")})`);
const unfinished = script.filter((c) => !statuses.get(c.commandId)!.includes("completed")).map((c) => `${c.commandId} ${c.action.kind}`);
check(unfinished.length === 0, `every script command completed within 120 s (${seconds} s; ${unfinished.length ? `unfinished: ${unfinished.join(", ")}` : `${script.length} commands`})`);
const counts = [...causes].map(([k, n]) => `${k} ${n}`).join(", ");
const least: Record<string, number> = { dig: 1, gather: 2, clear: 1, build: 4 };
check(Object.entries(least).every(([k, n]) => (causes.get(k) ?? 0) >= n), `blocks_changed by cause (${counts}; at least dig 1, gather 2, clear 1, build 4)`);

// The oak arrival radius is asserted at the walk's completion tick in Go
// (cmd/runtime TestDigAndBuildScriptCompletes): the script moves the walker on at once.
const end = await observer.snapshot("wld_island");
const walker = end.entities.find((e) => e.id === "ent_000001");
check(walker && !walker.activity, "walker is idle after the script");
const lastMove = script.findLast((c) => c.action.kind === "move_to");
const target = lastMove?.action.kind === "move_to" ? lastMove.action.position : undefined;
const { x, y, z } = walker.transform.position;
check(target && Math.hypot(x - target.x, y - target.y, z - target.z) < 1e-9, `walker stands where the last move_to sent it (${x}, ${y}, ${z})`);
const after = parse("BlockWorld", await (await fetch(blockUrl)).json());
verifyFingerprints(after);
const clear = script.find((c) => c.action.kind === "clear");
const cleared = clear?.action.kind === "clear" ? clear.action.sceneryId : undefined;
const tree = after.props.find((p) => p.id === cleared);
check(tree?.cleared === true, `the cleared tree is cleared in /blocks (${tree?.id}, ${tree?.assetId})`);
check(end.blocks.revision === lastEdit && lastEdit > 0, `snapshot blocks revision is the last blocks_changed seq (${lastEdit})`);
check(after.fingerprint === end.blocks.fingerprint && after.fingerprint !== full.fingerprint, `/blocks matches the snapshot fingerprint after the edits (${after.fingerprint})`);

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

/**
 * The breach script at SYMBIOS_TIME_SCALE=10, within 120 s of wall time: every command completes, a
 * flow event shows wb_lake at 5500 mm or less with its new fall (419,26,202) -> wb_river_03 (plan 5,
 * G2), and a consistent read (two snapshots with the same block revision around one /blocks) shows
 * the pond at 370 mm (G3) and the snapshot's fingerprint on /blocks. The lake flows on every water
 * step from its breach until rest, so that read comes from the quiet walk between the two digs.
 */
async function breachCheck(): Promise<void> {
  const scriptFile = new URL("../../../scripts/examples/breach.json", import.meta.url);
  const script = (JSON.parse(await readFile(scriptFile, "utf8")) as unknown[]).map((c) => parse("ActionCommand", c));
  check(script.length === 4 && script[1]?.action.kind === "dig" && script[3]?.action.kind === "dig", `breach script: move, dig the pond's bank, move, dig under the lake (${script.length} commands)`);
  const statuses = new Map<string, string[]>(script.map((c) => [c.commandId, []]));
  const newFall = "419,26,202,wb_river_03";
  let cursor = 0;
  let flows = 0;
  let lake: { seq: number; levelMm: number } | undefined;
  let agreed: { revision: number; snapshot: string; blocks: string; pondMm: number | undefined } | undefined;
  const blockUrl = `${runtimeUrl}/v1/worlds/wld_island/blocks`;
  const consistentRead = async () => {
    const a = await observer.snapshot("wld_island");
    const w = parse("BlockWorld", await (await fetch(blockUrl)).json());
    const b = await observer.snapshot("wld_island");
    if (a.blocks.revision !== b.blocks.revision || w.eventCursor < a.blocks.revision) return undefined;
    verifyFingerprints(w);
    const pondMm = w.water.find((x) => x.id === "wb_pond")?.levelMm;
    return pondMm === 370 ? { revision: a.blocks.revision, snapshot: a.blocks.fingerprint, blocks: w.fingerprint, pondMm } : undefined;
  };
  const started = Date.now();
  const deadline = started + 120_000;
  const done = () => [...statuses.values()].every((s) => s.includes("completed"));
  while (Date.now() < deadline && !(done() && lake !== undefined && agreed !== undefined)) {
    for (const event of await observer.backfill("wld_island", cursor)) {
      cursor = event.seq;
      const p = event.payload;
      if (p.type === "blocks_changed" && p.cause === "flow") {
        flows++;
        const b = p.water.bodies.find((x) => x.id === "wb_lake");
        if (lake === undefined && b !== undefined && b.levelMm <= 5500 && b.falls.some((f) => `${f.at.x},${f.at.y},${f.at.z},${f.to}` === newFall)) lake = { seq: event.seq, levelMm: b.levelMm };
      }
      if (p.type !== "action_status_changed" || !statuses.has(p.commandId)) continue;
      if (p.status === "failed" || p.status === "rejected" || p.status === "cancelled") {
        throw new Error(`smoke: ${p.commandId} (${p.kind}) ${p.status} at tick ${event.tick} (${p.reasonCode})`);
      }
      statuses.get(p.commandId)!.push(p.status);
    }
    // The pond's breach is answered within a few water steps; the lake's dig waits for the walk.
    if (agreed === undefined && statuses.get(script[1]!.commandId)!.includes("completed") && !statuses.get(script[3]!.commandId)!.includes("completed")) agreed = await consistentRead();
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  const seconds = ((Date.now() - started) / 1000).toFixed(1);
  const unfinished = script.filter((c) => !statuses.get(c.commandId)!.includes("completed")).map((c) => `${c.commandId} ${c.action.kind}`);
  check(unfinished.length === 0, `every breach command completed (${seconds} s; ${unfinished.length ? `unfinished: ${unfinished.join(", ")}` : `${script.length} commands`})`);
  check(agreed !== undefined, `/blocks shows wb_pond at 370 mm (${agreed?.pondMm} mm, block revision ${agreed?.revision})`);
  check(lake !== undefined, `a flow event shows wb_lake at 5500 mm or less with the new fall ${newFall} (event ${lake?.seq}, ${lake?.levelMm} mm)`);
  check(flows > 0, `flow events appeared (${flows})`);
  check(agreed!.snapshot === agreed!.blocks, `the snapshot and /blocks fingerprints agree (${agreed!.blocks})`);
  check(Date.now() - started <= 120_000, `within 120 s of wall time (${((Date.now() - started) / 1000).toFixed(1)} s)`);
}
