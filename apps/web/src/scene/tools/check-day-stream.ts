// Validates every message of the synthetic day stream and prints the first
// failures with their full issue lists (contract debugging aid).
//   node apps/web/src/scene/tools/check-day-stream.ts
import { validate } from "@symbios/contracts";
import { readFileSync } from "node:fs";
import { validateTerrain } from "../terrain/terrain-data.ts";
import { DayStream } from "../fixtures/day-stream.ts";

const file = new URL("../../../../../assets/runtime/terrain/island.json", import.meta.url);
const day = new DayStream(validateTerrain(JSON.parse(readFileSync(file, "utf8"))));
let bad = 0;
const types = new Map<string, number>();
for (const [i, m] of day.messages.entries()) {
  types.set(m.type, (types.get(m.type) ?? 0) + 1);
  const r = validate("StreamMessage", m);
  if (!r.ok && bad++ < 3) console.log(i, m.type, JSON.stringify(r.issues.slice(-6)), JSON.stringify(m).slice(0, 600));
}
console.log(`${day.messages.length} messages, ${bad} invalid`, Object.fromEntries(types));
if (bad > 0) process.exitCode = 1;
