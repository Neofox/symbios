import { expect, it } from "vitest";
import { validFixtures } from "../src/generated/fixtures.ts";
import { CURRENT_PROTOCOL_VERSION, parse, validate } from "../src/index.ts";

it("requires a complete fork proof and representable simulation time", () => {
  expect(CURRENT_PROTOCOL_VERSION).toBe("10.1.0");
  const run = parse("LabRun", validFixtures.LabRun.fork);
  const proof = run.fork!;
  for (const field of Object.keys(proof)) {
    const { [field as keyof typeof proof]: _, ...partial } = proof;
    expect(validate("LabRun", { ...run, fork: partial }).ok).toBe(false);
  }
  expect(validate("LabFork", { ...proof, parentDigest: "unverified" }).ok).toBe(false);
  for (const patch of [
    { protocolVersion: "9.2.0" }, { durationTicks: 90_071_992_547_410 },
    { commands: null }, { extra: 0 }, { fork: null },
  ]) expect(validate("LabRun", { ...run, ...patch }).ok).toBe(false);
  expect(validate("LabRun", { ...run, durationTicks: 90_071_992_547_409 }).ok).toBe(true);
});

it("keeps successful execution and replay separate from a failed scientific check", () => {
  const suite = parse("LabSuite", validFixtures.LabSuite.negative);
  expect(suite.rows[0]).toMatchObject({
    complete: true, reproducibility: "passed", judgment: "failed",
    failures: [{ rule: "channel_cut", tick: 72_000 }],
  });
});

it("bounds ordered history and layer pages and preserves known zero without soil", () => {
  const page = parse("LabHistoryPage", validFixtures.LabHistoryPage.bank);
  const layer = parse("LabLayerPage", validFixtures.LabLayerPage.dry);
  expect(layer.tiles[0]?.sample?.depthMm).toBe(0);
  expect(layer.tiles[0]?.sample?.soil).toBeUndefined();
  expect(validate("LabLayerPage", { ...layer, type: "lab_fields" }).ok).toBe(false);
  for (const count of [0, 256, 257]) {
    expect(validate("LabHistoryPage", { ...page, samples: Array(count).fill(page.samples[0]) }).ok).toBe(count === 256);
    expect(validate("LabLayerPage", { ...layer, tiles: Array(count).fill(layer.tiles[0]) }).ok).toBe(count === 256);
  }
  const request = parse("LabRequest", validFixtures.LabRequest.layer);
  expect(request.layer).toEqual(layer.request);
  for (const patch of [{ generation: -1 }, { width: 257 }, { layer: "unknown" }]) {
    expect(validate("LabLayerRequest", { ...layer.request, ...patch }).ok).toBe(false);
  }
});
