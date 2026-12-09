// Validates every message of the synthetic day stream against the contracts, and every recorded
// position against the island's block export, and prints the first failures (contract and fixture
// debugging aid).
//   node apps/web/src/scene/tools/check-day-stream.ts
import { validate } from "@symbios/contracts";
import { DayStream } from "../fixtures/day-stream.ts";
import { islandBlocks } from "../fixtures/island-export.ts";

// The committed starting export, verified (contract, codec and fingerprints) into a store.
const { world, ground } = islandBlocks();
const day = new DayStream();
let bad = 0;
const types = new Map<string, number>();
for (const [i, m] of day.messages.entries()) {
  types.set(m.type, (types.get(m.type) ?? 0) + 1);
  const r = validate("StreamMessage", m);
  if (!r.ok && bad++ < 3) console.log(i, m.type, JSON.stringify(r.issues.slice(-6)), JSON.stringify(m).slice(0, 600));
}

// The summaries must name the export, or the replay never publishes its blocks.
let summaries = 0;
let foreign = 0;
for (const m of day.messages) {
  const blocks = m.type === "snapshot" ? m.snapshot.blocks : m.type === "heartbeat" ? m.blocks : undefined;
  if (!blocks) continue;
  summaries++;
  if (blocks.fingerprint !== world.fingerprint || blocks.revision !== 0) foreign++;
}

// Every pose and action target stands on block support at its own elevation.
let off = 0;
let positions = 0;
const check = (what: string, q: { x: number; y: number; z: number }) => {
  positions++;
  const top = ground.supportBelow(q.x, q.y, q.z)?.topY;
  if (top === undefined || Math.abs(top - q.y) > 1e-9) {
    if (off++ < 5) console.log(`${what} at (${q.x}, ${q.y}, ${q.z}) stands off its support (${top})`);
  }
};
for (const m of day.messages) {
  if (m.type === "delta") {
    for (const p of m.delta.poses ?? []) {
      check(`pose ${p.entityId}`, p.transform.position);
      if (p.activity?.targetPosition) check(`${p.activity.kind} target`, p.activity.targetPosition);
    }
  } else if (m.type === "event" && m.event.payload.type === "entity_created") check(`created ${m.event.payload.entityId}`, m.event.payload.transform.position);
}

console.log(`${day.messages.length} messages, ${bad} invalid`, Object.fromEntries(types));
console.log(`${summaries} block summaries, ${foreign} not naming the export ${world.fingerprint}`);
console.log(`${positions} positions, ${off} off their block support`);
if (bad > 0 || foreign > 0 || off > 0) process.exitCode = 1;
