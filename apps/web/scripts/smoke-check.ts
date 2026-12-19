// Smoke check run by scripts/smoke.sh against live processes. Validates the
// Go runtime's responses with the TypeScript validators (cross-language
// contract check) and exercises the mind over HTTP. Exits non-zero on failure.
import { readFile, writeFile } from "node:fs/promises";
import { type DecisionRequest, mergePartial, parse, verifyFingerprints, type WorldEvent } from "@symbios/contracts";
import { DecisionRequestFixtures } from "@symbios/contracts/fixtures";
import islandManifest from "../../../worlds/island/manifest.json" with { type: "json" };
import { blocksChangedOf, joinedChange } from "../src/scene/blocks/events.ts";
import { PlantBatch } from "../src/scene/blocks/plant-batch.ts";
import { BlockStore } from "../src/scene/blocks/store.ts";
import { ObserverClient } from "../src/observer.ts";

const runtimeUrl = process.env.SMOKE_RUNTIME_URL!;
const mindUrl = process.env.SMOKE_MIND_URL!;
const adminToken = process.env.SMOKE_ADMIN_TOKEN!;
const mindToken = process.env.SMOKE_MIND_TOKEN!;

function check(cond: unknown, msg: string): asserts cond {
  if (!cond) throw new Error(`smoke: ${msg}`);
  console.log(`  ok  ${msg}`);
}

// Set just one private age on a disposable copy. The unmodified public
// opening must still match the installed export for the runtime to start.
if (process.argv.includes("--prepare-vegetation")) {
  const manifest = parse("WorldManifest", structuredClone(islandManifest));
  const { founders, species } = manifest.vegetation;
  const carrot = founders.find(f => f.species === "flora.carrot")!;
  carrot.ageMs = species.find(s => s.slug === carrot.species)!.maxAgeMs - 1;
  await writeFile(process.argv[3]!, JSON.stringify(parse("WorldManifest", manifest)), { flag: "wx" });
  process.exit(0);
}

const observer = new ObserverClient(runtimeUrl);
if (process.argv.includes("--vegetation")) {
  await vegetationCheck();
  process.exit(0);
}

// Replay the public log with the actual viewer's batch assembler and
// block store, then compare an independently verified late download.
async function vegetationCheck(): Promise<void> {
  const { worldId, blocks } = parse("WorldManifest", islandManifest);
  const { epoch } = await observer.snapshot(worldId);
  const opening = await observer.blocks(worldId, { epoch });
  let store = BlockStore.fromFull(opening, blocks);
  const carrot = store.plants.find(p => p.species === "flora.carrot");
  check(carrot?.stage === "sprout", "opening carrot is a live sprout");
  const ownerId = carrot.ownerId;
  const batch = new PlantBatch();
  const decode = blocksChangedOf(blocks);
  const deadline = Date.now() + 60_000;
  let cursor = opening.eventCursor;
  let changed = 0;
  // Water keeps moving between requests. Replay only through the cursor
  // each HTTP response actually represents, including the last batch part.
  async function replay(through = Infinity): Promise<void> {
    for (const event of await observer.backfill(worldId, cursor)) {
      if (event.seq > through) break;
      cursor = event.seq;
      const parts = batch.push(event);
      if (!parts) continue;
      const change = joinedChange(parts, decode);
      if (!change) continue;
      store = store.applyChange(change, cursor).store;
      if (event.payload.type === "blocks_changed" && event.payload.cause === "vegetation") {
        check(event.tick === 3_000 && store.plant(ownerId)?.stage === "withered",
          `age limit withered ${ownerId} at the first vegetation interval`);
        changed = cursor;
      }
    }
    if (through !== Infinity && (cursor !== through || batch.pending)) throw Error("incomplete replay");
  }
  while (!changed && Date.now() < deadline) {
    await replay();
    if (!changed) await new Promise(resolve => setTimeout(resolve, 100));
  }
  check(changed > 0 && !batch.pending, "received the complete vegetation edit");
  const late = new ObserverClient(runtimeUrl);
  const summary = await late.snapshot(worldId);
  await replay(summary.eventCursor);
  check(summary.epoch === epoch && summary.blocks.revision === store.eventCursor &&
    store.fingerprint === summary.blocks.fingerprint, `snapshot matches replay at revision ${summary.blocks.revision}`);
  const fresh = await late.blocks(worldId, { epoch });
  verifyFingerprints(fresh);
  await replay(fresh.eventCursor);
  check(fresh.fingerprint === store.fingerprint && fresh.fingerprint !== opening.fingerprint &&
    fresh.plants.some(p => p.ownerId === carrot.ownerId && p.stage === "withered"),
    `late join after vegetation matches replay at cursor ${fresh.eventCursor}`);
  check(!/"(ageMs|biomass|cohorts|waterRequestedMl|nutrientReserve|effectiveLight|lineage|limitingFactor)":/.test(JSON.stringify(fresh.plants)),
    "public plants omit private ecology");
  check((await fetch(`${runtimeUrl}/v1/lab/vegetation`)).status === 404, "no private vegetation route on the live runtime");
}

// The lake's new fall once its edge is dug (plan 5, G2): the merged lake spills over wb_river_11's
// lip at (425,26,166) into wb_river_08.
const newFall = "425,26,166,wb_river_08";

// The pond once its bank is dug (plan 5, G3): it spreads into the dug cell, 2625 mm to 2622 mm.
const pondBreachedMm = 2622;

/**
 * Reads the breach's events in seq order: each script command's statuses (a failed, rejected or
 * cancelled one throws), the flow events, and the first flow event that shows wb_lake at 5500 mm
 * or less with its new fall (425,26,166) -> wb_river_08 (plan 5, G2).
 */
class BreachScan {
  readonly statuses: Map<string, string[]>;
  // Water changes are partial replacements. Keep only updates to the pond so
  // a backfill that runs ahead of the observers cannot change their expectation.
  private readonly pondChanges: { seq: number; levelMm: number | undefined }[] = [];
  flows = 0;
  lake: { seq: number; tick: number; levelMm: number } | undefined;
  cursor = 0;

  constructor(script: { commandId: string }[]) {
    this.statuses = new Map(script.map((c) => [c.commandId, []]));
  }

  take(event: WorldEvent): void {
    this.cursor = event.seq;
    const p = event.payload;
    if (p.type === "blocks_changed") {
      const pond = p.water.bodies.find((body) => body.id === "wb_pond");
      if (p.water.removed.includes("wb_pond")) this.pondChanges.push({ seq: event.seq, levelMm: undefined });
      else if (pond) this.pondChanges.push({ seq: event.seq, levelMm: pond.levelMm });
      if (p.cause !== "flow") return;
      this.flows++;
      const b = p.water.bodies.find((x) => x.id === "wb_lake");
      if (this.lake === undefined && b !== undefined && b.levelMm <= 5500 && b.falls.some((f) => `${f.at.x},${f.at.y},${f.at.z},${f.to}` === newFall)) {
        this.lake = { seq: event.seq, tick: event.tick, levelMm: b.levelMm };
      }
    }
    if (p.type !== "action_status_changed" || !this.statuses.has(p.commandId)) return;
    if (p.status === "failed" || p.status === "rejected" || p.status === "cancelled") {
      throw new Error(`smoke: ${p.commandId} (${p.kind}) ${p.status} at tick ${event.tick} (${p.reasonCode})`);
    }
    this.statuses.get(p.commandId)!.push(p.status);
  }

  pondAt(revision: number): number | undefined {
    return this.pondChanges.findLast((change) => change.seq <= revision)?.levelMm;
  }

  completed(id: string): boolean {
    return this.statuses.get(id)!.includes("completed");
  }

  done(): boolean {
    return [...this.statuses.keys()].every((id) => this.completed(id));
  }

  unfinished(): string[] {
    return [...this.statuses.keys()].filter((id) => !this.completed(id));
  }
}

// Check the pond during the walk, then return as soon as the lake drains.
// smoke.sh kills the runtime mid-drain and runs --restarted on the same store.
if (process.argv.includes("--breach")) {
  if (process.argv.includes("--restarted")) await restartedBreachCheck();
  else await breachCheck();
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
mergePartial(full, partial);
await new Promise((r) => setTimeout(r, 500));
const second = await observer.snapshot("wld_island");
check(second.tick > first.tick && second.epoch === first.epoch, `world advances (tick ${first.tick} -> ${second.tick}, same epoch)`);
const events = await observer.backfill("wld_island", 0);
check(events[0]?.payload.type === "world_started", `event backfill validates (${events.length} events, gapless)`);
const rateFrom = { tick: second.tick, at: Date.now() };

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
// The summary revision: the seq of the last blocks_changed (of a plant batch
// sent in parts, its final part) or snow_cover_changed.
let lastRevision = 0;
let cursor = 0;
const started = Date.now();
const deadline = started + 120_000;
const done = () => [...statuses.values()].every((s) => s.includes("completed"));
while (Date.now() < deadline && !done()) {
  for (const event of await observer.backfill("wld_island", cursor)) {
    cursor = event.seq;
    const payload = event.payload;
    if (payload.type === "blocks_changed") causes.set(payload.cause, (causes.get(payload.cause) ?? 0) + 1);
    if (payload.type === "snow_cover_changed") lastRevision = event.seq;
    if (payload.type === "blocks_changed" && (payload.plants === undefined || payload.plants.part + 1 === payload.plants.parts)) lastRevision = event.seq;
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
console.log(`  tick rate ${tickRate(rateFrom, end.tick)} (dig and build)`);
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
check(end.blocks.revision === lastRevision && lastRevision > 0, `snapshot blocks revision is the last blocks_changed or snow_cover_changed seq (${lastRevision})`);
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
 * Ticks per wall second since `from`. At SYMBIOS_TIME_SCALE=10 the loop steps every 10 ms, so 100
 * ticks/s means no tick was skipped; the runtime's ticker drops ticks a slow commit overruns.
 */
function tickRate(from: { tick: number; at: number }, tick: number): string {
  const rate = (tick - from.tick) / ((Date.now() - from.at) / 1000);
  return `${rate.toFixed(1)} ticks/s of 100 at SYMBIOS_TIME_SCALE=10 (${tick - from.tick} ticks in ${((Date.now() - from.at) / 1000).toFixed(1)} s)`;
}

async function breachScript() {
  const scriptFile = new URL("../../../scripts/examples/breach.json", import.meta.url);
  const script = (JSON.parse(await readFile(scriptFile, "utf8")) as unknown[]).map((c) => parse("ActionCommand", c));
  check(script.length === 4 && script[1]?.action.kind === "dig" && script[3]?.action.kind === "dig", `breach script: move, dig the pond's bank, move, dig under the lake (${script.length} commands)`);
  return script;
}

/**
 * A consistent read (two snapshots with the same block revision around one /blocks of the same
 * epoch), or undefined when the world moved between them.
 */
async function consistentRead(client: ObserverClient) {
  const a = await client.snapshot("wld_island");
  const w = await client.blocks(a.worldId, { epoch: a.epoch });
  const b = await client.snapshot("wld_island");
  if (a.epoch !== b.epoch || a.blocks.revision !== b.blocks.revision || w.eventCursor < a.blocks.revision) return undefined;
  verifyFingerprints(w);
  return { tick: a.tick, epoch: a.epoch, revision: a.blocks.revision, snapshot: a.blocks.fingerprint, blocks: w.fingerprint, pondMm: w.water.find((x) => x.id === "wb_pond")?.levelMm };
}

/**
 * The breach script at SYMBIOS_TIME_SCALE=10, within 120 s of wall time: every command completes, a
 * flow event shows wb_lake at 5500 mm or less with its new fall (425,26,166) -> wb_river_08 (plan 5,
 * G2), and a consistent read shows the pond at 2622 mm (G3) and the snapshot's fingerprint on /blocks.
 * The lake flows on every water step from its breach until rest, so that read comes from the quiet
 * walk between the two digs.
 */
async function breachCheck(): Promise<void> {
  const script = await breachScript();
  const scan = new BreachScan(script);
  let agreed: Awaited<ReturnType<typeof consistentRead>>;
  const from = { tick: (await observer.snapshot("wld_island")).tick, at: Date.now() };
  const started = Date.now();
  const deadline = started + 120_000;
  while (Date.now() < deadline && scan.lake === undefined) {
    for (const event of await observer.backfill("wld_island", scan.cursor)) scan.take(event);
    // The pond's breach is answered within a few water steps; the lake's dig waits for the walk.
    if (agreed === undefined && scan.completed(script[1]!.commandId) && !scan.completed(script[3]!.commandId)) {
      const read = await consistentRead(observer);
      if (read?.pondMm === pondBreachedMm) agreed = read;
    }
    if (scan.lake === undefined) await new Promise((resolve) => setTimeout(resolve, 100));
  }
  const seconds = ((Date.now() - started) / 1000).toFixed(1);
  const unfinished = scan.unfinished();
  check(unfinished.length === 0, `every breach command completed (${seconds} s; ${unfinished.length ? `unfinished: ${unfinished.join(", ")}` : `${script.length} commands`})`);
  check(agreed !== undefined, `/blocks shows wb_pond at ${pondBreachedMm} mm (${agreed?.pondMm} mm, block revision ${agreed?.revision})`);
  check(scan.lake !== undefined, `a flow event shows wb_lake at 5500 mm or less with the new fall ${newFall} (event ${scan.lake?.seq}, ${scan.lake?.levelMm} mm)`);
  check(scan.flows > 0, `flow events appeared (${scan.flows})`);
  check(agreed!.snapshot === agreed!.blocks, `the snapshot and /blocks fingerprints agree (${agreed!.blocks})`);
  check(Date.now() - started <= 120_000, `within 120 s of wall time (${((Date.now() - started) / 1000).toFixed(1)} s)`);
  console.log(`  tick rate ${tickRate(from, (await observer.snapshot("wld_island")).tick)} (breach)`);
}

/**
 * The breach after smoke.sh killed its runtime mid-drain (kill -9) and restarted it on the same
 * store. Reads the durable history from cursor 0 across the restart: breachCheck's command, G2 and
 * fingerprint checks; exactly one world_started{cold_start} at seq 1 and one later
 * world_started{restored} in another epoch, restored from a tick at or after the event before it;
 * gapless seqs (ObserverClient.backfill refuses a gap); flow events after the restart. The quiet
 * walk between digs is over. Soil exchanges can change the pond after its initial spill. Two
 * independent ObserverClients each make a consistent read at the same block revision, in the
 * restored epoch, with equal fingerprints and the pond level recorded at that revision.
 */
async function restartedBreachCheck(): Promise<void> {
  const script = await breachScript();
  const scan = new BreachScan(script);
  const starts: { event: WorldEvent; before: number | undefined }[] = [];
  let lastTick: number | undefined;
  let flowsBefore = 0;
  const observers = [new ObserverClient(runtimeUrl), new ObserverClient(runtimeUrl)];
  let reads: [NonNullable<Awaited<ReturnType<typeof consistentRead>>>, NonNullable<Awaited<ReturnType<typeof consistentRead>>>] | undefined;
  let attempts = 0;
  const restored = () => starts.find((s) => s.event.payload.type === "world_started" && s.event.payload.mode === "restored");
  const started = Date.now();
  const deadline = started + 120_000;
  while (Date.now() < deadline) {
    for (const event of await observer.backfill("wld_island", scan.cursor, 1_000)) {
      if (event.payload.type === "world_started") {
        starts.push({ event, before: lastTick });
        if (event.payload.mode === "restored") flowsBefore = scan.flows;
      }
      scan.take(event);
      lastTick = event.tick;
    }
    const r = restored();
    if (reads === undefined && r !== undefined && r.event.payload.type === "world_started") {
      attempts++;
      const [x, y] = await Promise.all(observers.map(consistentRead));
      if (x !== undefined && y !== undefined && x.tick >= 3_000 && y.tick >= 3_000 && x.revision === y.revision) reads = [x, y];
    }
    // A successful read can be newer than this iteration's event page.
    if (reads && scan.cursor >= reads[0].revision && scan.done() && scan.lake && scan.flows > flowsBefore) break;
    // Two full downloads can take longer than a water step. Back off while the lake drains.
    const delay = reads ? 100 : Math.min(1_000, 100 * (attempts + 1));
    await new Promise((resolve) => setTimeout(resolve, delay));
  }
  const seconds = ((Date.now() - started) / 1000).toFixed(1);
  const unfinished = scan.unfinished();
  check(unfinished.length === 0, `every breach command completed across the restart (${seconds} s; ${unfinished.length ? `unfinished: ${unfinished.join(", ")}` : `${script.length} commands`})`);
  check(scan.lake !== undefined, `a flow event shows wb_lake at 5500 mm or less with the new fall ${newFall} (event ${scan.lake?.seq}, ${scan.lake?.levelMm} mm)`);
  check(scan.cursor > 0, `seqs 1..${scan.cursor} gapless across the restart`);
  const cold = starts[0]?.event;
  const restart = restored()?.event;
  check(
    starts.length === 2 && cold?.seq === 1 && cold.payload.type === "world_started" && cold.payload.mode === "cold_start",
    `exactly one world_started{cold_start}, at seq 1, and one restart (${starts.map((s) => `seq ${s.event.seq} ${s.event.payload.type === "world_started" ? s.event.payload.mode : ""}`).join(", ")})`,
  );
  check(
    restart?.payload.type === "world_started" && cold?.payload.type === "world_started" && restart.payload.epoch !== cold.payload.epoch,
    `world_started{restored} at seq ${restart?.seq} in a new epoch (${cold?.payload.type === "world_started" ? cold.payload.epoch : "?"} -> ${restart?.payload.type === "world_started" ? restart.payload.epoch : "?"})`,
  );
  const before = restored()?.before;
  const from = restart?.payload.type === "world_started" ? restart.payload.restoredFromTick : undefined;
  check(from !== undefined && before !== undefined && from >= before, `restored from tick ${from}, at or after the event before it (tick ${before})`);
  check(scan.flows > flowsBefore, `the lake flows on after the restart (${scan.flows - flowsBefore} flow events after it, ${scan.flows} in all)`);
  check(reads !== undefined, `two observers made consistent reads after soil exchange at the same block revision (${reads?.[0].revision}; ${attempts} attempts)`);
  const epoch = restart?.payload.type === "world_started" ? restart.payload.epoch : undefined;
  const [x, y] = reads!;
  check(x.epoch === epoch && y.epoch === epoch, `both observers read the restored epoch (${x.epoch})`);
  check(x.snapshot === x.blocks && y.snapshot === y.blocks && x.blocks === y.blocks, `the snapshot and /blocks fingerprints agree for both observers (${x.blocks})`);
  check(scan.cursor >= x.revision, `event history covers block revision ${x.revision}`);
  check(scan.pondAt(scan.lake.seq) === pondBreachedMm, `the durable log records the ${pondBreachedMm} mm pond at the lake breach`);
  const expected = scan.pondAt(x.revision);
  check(expected !== undefined && x.pondMm === expected && y.pondMm === expected,
    `both /blocks pond levels match the log at revision ${x.revision} (expected ${expected} mm, got ${x.pondMm} and ${y.pondMm} mm)`);
  check(Date.now() - started <= 120_000, `within 120 s of wall time after the restart (${seconds} s)`);
}
