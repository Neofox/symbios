// Compare the dry run with the final report, then verify on-disk bytes.
// A reproducible ecological failure is valid evidence. This check does
// not replace the scientific verifiers or change their judgments.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { createReadStream, existsSync, readFileSync, writeFileSync } from "node:fs";
import { basename, join, relative } from "node:path";
import { pipeline } from "node:stream/promises";
import { createGunzip } from "node:zlib";
import { parse } from "../../../../packages/contracts/src/index.ts";

const [root, matrix, checkpointList] = process.argv.slice(2);
assert(root && matrix, "Use check-storage.mjs SUITE_DIR DRY_RUN_TXT [NEW_CHECKPOINT_LIST]");
const read = (type, path) => parse(type, JSON.parse(readFileSync(path, "utf8")));
const suite = read("LabSuite", join(root, "suite.json"));
const lines = readFileSync(matrix, "utf8").trimEnd().split("\n");
assert(suite.rows.length > 0);
assert.equal(suite.rows.length, lines.length);
if (!suite.partial) {
  assert.equal(suite.profile, "full");
  assert.equal(lines.length, 179);
}
const totals = { recordings: 0, files: 0, hashedBytes: 0, compressedTables: 0, rawTableBytes: 0, tableBytes: 0 };
const seen = new Set();
const matrices = new Map();
const checkpoints = new Set();

async function measureTable(input, hash, packed) {
  // W7 indexes hash stored bytes. Native vegetation hashes original bytes.
  // Unindexed alternate-sampling tables have only a gzip integrity check.
  if (hash && !packed) input.on("data", chunk => hash.update(chunk));
  await pipeline(input, createGunzip(), async data => {
    for await (const chunk of data) {
      if (packed) hash.update(chunk);
      totals.rawTableBytes += chunk.length;
    }
  });
  totals.tableBytes += input.bytesRead;
  totals.compressedTables++;
}

async function verify(dir, entry, packed = false) {
  assert.match(entry.file, /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/);
  const path = join(dir, entry.file);
  const hash = createHash("sha256");
  if (packed) assert(!existsSync(path), path);
  const table = packed || /\.(csv|jsonl)\.gz$/.test(path);
  const input = createReadStream(packed ? path + ".gz" : path);
  if (table) {
    await measureTable(input, hash, packed);
  } else {
    for await (const chunk of input) hash.update(chunk);
  }
  assert.equal(hash.digest("hex"), entry.fileDigest ?? entry.digest, path);
  if (entry.fileDigest && /^checkpoint-[0-9]{12}\.gz$/.test(entry.file)) {
    checkpoints.add(relative(root, path));
  }
  totals.hashedBytes += input.bytesRead;
  totals.files++;
}

async function recording(dir, row) {
  const { metrics, ...run } = read("LabRun", join(dir, "run.json"));
  assert(run.complete, dir);
  assert.deepEqual(run.key, row.key);
  assert.equal(run.durationTicks, row.durationTicks);
  assert.equal(run.inputDigest, row.inputDigest);
  assert.equal(run.runDigest, row.runDigest);
  assert.equal(run.files.find(f => f.file === "history.jsonl.gz")?.digest, run.historyDigest);
  for (const entry of [...run.files, ...run.checkpoints]) await verify(dir, entry);
  totals.recordings++;
  return run;
}

for (const [i, row] of suite.rows.entries()) {
  const { family, caseId, arm, seed } = row.key;
  assert.equal(lines[i], `${family}/${caseId}/${arm} seed=${seed} ticks=${row.durationTicks} checks=${row.checks.join(",")} dir=${row.directory}`);
  assert(row.directory.split("/").every(part => /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/.test(part)));
  assert(!seen.has(row.directory));
  seen.add(row.directory);
  assert(row.complete && !row.error && row.judgment !== "unjudged", row.directory);
  assert.notEqual(row.reproducibility, "failed");
  const run = await recording(join(root, row.directory), row);
  if (row.checks.includes("repeat")) {
    assert.equal(row.reproducibility, "passed");
    const name = /^(irrigation|retention)\//.test(row.directory) ? basename(row.directory) : row.directory;
    const repeat = await recording(join(root, "repeat", name), row);
    assert.deepEqual(repeat, run, name);
  }
  if (row.checks.includes("sampling")) {
    const base = caseId === "irrigation" ? "native" : join("native", caseId);
    for (const name of ["sites", "regions", "budget", "bodies"]) {
      await measureTable(createReadStream(join(root, base, "sample-" + arm, name + ".csv.gz")));
    }
  }
  if (family !== "vegetation") continue;
  if (row.directory.includes("-repeat/")) {
    const original = matrices.get(row.directory.replace("-repeat/", "/"));
    assert.equal(row.reproducibility, "passed");
    assert.equal(run.evidenceDigest, original, row.directory);
  } else {
    matrices.set(row.directory, run.evidenceDigest);
  }
  const dir = join(root, "native", row.directory);
  const report = read("LabReport", join(dir, "report.json"));
  assert.equal(report.seed, seed);
  assert.equal(report.experiment.caseId, caseId);
  assert.equal(report.experiment.arm, arm);
  assert.equal(report.durationTicks, row.durationTicks);
  const v = report.vegetation;
  assert(v.complete);
  assert.deepEqual(read("LabCheckpointIndex", join(dir, "checkpoints.json")), v.checkpointIndex);
  for (const entry of v.files) await verify(dir, entry, entry.file === "samples.jsonl" || entry.file.endsWith(".csv"));
  for (const entry of v.checkpointIndex.checkpoints) await verify(dir, entry);
}
if (checkpointList) {
  writeFileSync(checkpointList, [...checkpoints].join("\n"), { flag: "wx", mode: 0o600 });
}
console.log({ rows: suite.rows.length, partial: suite.partial, ...totals });
