// Independent file check for the two local W7 suite trees. The native
// verifiers own the scientific criteria. This compares their W7 recordings.
import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { createReadStream, readFileSync } from "node:fs";
import { basename, join } from "node:path";
import { parse } from "../../../../packages/contracts/src/index.ts";

const roots = process.argv.slice(2);
assert.equal(roots.length, 2, "Use check-repeats.mjs FIRST_SUITE_DIR SECOND_SUITE_DIR");
const read = (type, path) => parse(type, JSON.parse(readFileSync(path, "utf8")));
const [left, right] = roots.map(dir => read("LabSuite", join(dir, "suite.json")));
assert.deepEqual(left, right);
assert(left.rows.length > 0);
let files = 0, bytes = 0;
for (const row of left.rows) {
  assert(row.complete && !row.error, row.directory);
  assert(row.directory.split("/").every(part => /^[a-zA-Z0-9][a-zA-Z0-9_.-]*$/.test(part)));
  const pair = [];
  for (const root of roots) {
    const dir = join(root, row.directory);
    const { metrics, ...run } = read("LabRun", join(dir, "run.json"));
    assert(run.complete);
    assert.equal(run.runDigest, row.runDigest);
    assert.equal(run.inputDigest, row.inputDigest);
    assert.deepEqual(run.key, row.key);
    assert.equal(run.durationTicks, row.durationTicks);
    for (const entry of [...run.files, ...run.checkpoints]) {
      assert.equal(basename(entry.file), entry.file);
      const hash = createHash("sha256");
      for await (const data of createReadStream(join(dir, entry.file))) {
        hash.update(data);
        bytes += data.length;
      }
      assert.equal(hash.digest("hex"), entry.fileDigest ?? entry.digest, entry.file);
      files++;
    }
    pair.push(run);
  }
  assert.deepEqual(pair[0], pair[1], row.directory);
}
console.log({ rows: left.rows.length, files, bytes });
