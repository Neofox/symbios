import { ContractValidationError, type WorldEvent } from "@symbios/contracts";
import { WorldEventFixtures, WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it } from "vitest";
import { ObserverClient, ObserverHttpError } from "../src/observer.ts";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

function event(seq: number): WorldEvent {
  const base = Object.values(WorldEventFixtures)[0]!;
  return { ...structuredClone(base), worldId: "wld_island", seq };
}

describe("ObserverClient", () => {
  it("validates snapshots", async () => {
    const snap = Object.values(WorldSnapshotFixtures)[0]!;
    const ok = new ObserverClient("http://rt", async () => json(200, snap));
    expect((await ok.snapshot("wld_island")).worldId).toBe(snap.worldId);
    const bad = new ObserverClient("http://rt", async () => json(200, { ...snap, tick: -1 }));
    await expect(bad.snapshot("wld_island")).rejects.toBeInstanceOf(ContractValidationError);
  });

  it.each(["1.0.0-draft.1", "3.0.0"])("rejects a snapshot from protocol %s as incompatible", async (protocolVersion) => {
    const snap = Object.values(WorldSnapshotFixtures)[0]!;
    const client = new ObserverClient("http://runtime", async () => json(200, { ...snap, protocolVersion }));
    await expect(client.snapshot(snap.worldId)).rejects.toMatchObject({
      name: "ObserverProtocolError",
      code: "incompatible_version",
      receivedVersion: protocolVersion,
    });
  });

  it("backfills across pages and enforces gapless seqs", async () => {
    const pages: Record<string, unknown> = {
      "0": { worldId: "wld_island", events: [event(1), event(2)], cursor: 2, hasMore: true },
      "2": { worldId: "wld_island", events: [event(3)], cursor: 3, hasMore: false },
    };
    const client = new ObserverClient("http://rt/", async (input) => {
      const after = new URL(String(input)).searchParams.get("after")!;
      return json(200, pages[after]);
    });
    expect((await client.backfill("wld_island", 0)).map((e) => e.seq)).toEqual([1, 2, 3]);

    const gappy = new ObserverClient("http://rt", async () =>
      json(200, { worldId: "wld_island", events: [event(5)], cursor: 5, hasMore: false }),
    );
    await expect(gappy.backfill("wld_island", 3)).rejects.toThrow(/gap/);
  });

  it("surfaces ApiErrors (409 means resync)", async () => {
    const client = new ObserverClient("http://rt", async () => json(409, { code: "conflict", message: "cursor ahead" }));
    const err = await client.backfill("wld_island", 99).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ObserverHttpError);
    expect((err as ObserverHttpError).error?.code).toBe("conflict");
  });
});
