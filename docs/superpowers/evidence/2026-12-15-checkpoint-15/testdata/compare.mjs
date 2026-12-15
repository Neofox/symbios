// Run against the matching archived format 14 forest-island/single arm.
// Read the opaque State length from Lab's gzip wrapper, never restore that save.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { gunzipSync } from "node:zlib";

const [, , arm, log] = process.argv;
const read = (name) => readFileSync(join(arm, name));
const report = JSON.parse(read("report.json"));
const trial = readFileSync(log, "utf8");
assert.match(trial, /--- PASS: TestForestResume /);
assert.ok(report.passed && report.vegetation.complete);
assert.equal(report.experiment.caseId, "forest-island");
assert.equal(report.seed, 20261207);
assert.equal(report.checkpoints.length, 181);
assert.equal(report.vegetation.inputDigest, createHash("sha256").update(read("inputs.json")).digest("hex"));
assert.ok(trial.includes("format=15 inputs=" + report.vegetation.inputDigest));

const states = Array.from(trial.matchAll(/dawn,(\d+),([0-9a-f]{64}),(\d+)/g));
const sizes = new Map(Array.from(trial.matchAll(/bytes,(\d+),(\d+)/g), ([, tick, n]) => [Number(tick), Number(n)]));
assert.equal(states.length, 181);
assert.equal(sizes.size, 180);
console.log("day,tick,stateHash,eventCursor,format14Bytes,format15Bytes");
for (const [day, point] of report.checkpoints.entries()) {
  const { tick, hash, eventCursor } = point;
  assert.equal(tick, day * 432000);
  assert.equal(states[day][0], ["dawn", tick, hash, eventCursor].join(","));
  const name = "checkpoint-" + String(tick).padStart(12, "0") + ".gz";
  const data = read(name);
  const ref = report.vegetation.checkpointIndex.checkpoints[day];
  assert.equal(name, ref.file);
  assert.equal(createHash("sha256").update(data).digest("hex"), ref.fileDigest);
  const { State } = JSON.parse(gunzipSync(data, { maxOutputLength: 256 << 20 }));
  assert.ok(day === 0 || sizes.get(tick) > 0);
  // Day zero is the initial state. The first restart is on day one.
  console.log([day, tick, hash, eventCursor, Buffer.byteLength(State, "base64"), sizes.get(tick) ?? ""].join(","));
}
