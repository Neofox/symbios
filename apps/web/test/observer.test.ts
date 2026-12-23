import { ContractValidationError, parse, type BlockWorld, type WorldEvent } from "@symbios/contracts";
import { WorldEventFixtures, WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { describe, expect, it, vi } from "vitest";
import tinyJson from "../../../contracts/v1/fixtures/valid/BlockWorld/tiny.json" with { type: "json" };
import { ObserverClient, ObserverHttpError } from "../src/observer.ts";

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });

function event(seq: number): WorldEvent {
  const base = Object.values(WorldEventFixtures)[0]!;
  return { ...structuredClone(base), worldId: "wld_island", seq };
}

/** A fetch that answers nothing (or headers only, with a body that never ends) until its signal aborts. */
const hanging = (after: "request" | "headers"): typeof fetch =>
  (_input, init) => {
    const signal = init?.signal ?? undefined;
    return new Promise<Response>((resolve, reject) => {
      if (after === "request") {
        signal?.addEventListener("abort", () => reject(signal.reason));
        return;
      }
      const body = new ReadableStream<Uint8Array>({
        start(controller) {
          controller.enqueue(new TextEncoder().encode('{"worldId":'));
          signal?.addEventListener("abort", () => controller.error(signal.reason));
        },
      });
      resolve(new Response(body, { status: 200, headers: { "content-type": "application/json" } }));
    });
  };

describe("ObserverClient", () => {
  it("calls the global fetch unbound, as browsers require (an unbound call, or Illegal invocation)", async () => {
    const snap = Object.values(WorldSnapshotFixtures)[0]!;
    vi.stubGlobal("fetch", function (this: unknown) {
      if (this !== undefined && this !== globalThis) throw new TypeError("Illegal invocation");
      return Promise.resolve(json(200, snap));
    });
    try {
      expect((await new ObserverClient("http://rt").snapshot("wld_island")).worldId).toBe(snap.worldId);
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("validates snapshots", async () => {
    const snap = Object.values(WorldSnapshotFixtures)[0]!;
    const ok = new ObserverClient("http://rt", async () => json(200, snap));
    expect((await ok.snapshot("wld_island")).worldId).toBe(snap.worldId);
    const bad = new ObserverClient("http://rt", async () => json(200, { ...snap, tick: -1 }));
    await expect(bad.snapshot("wld_island")).rejects.toBeInstanceOf(ContractValidationError);
  });

  it.each(["1.0.0-draft.1", "2.1.0"])("rejects a snapshot from protocol %s as incompatible", async (protocolVersion) => {
    const snap = Object.values(WorldSnapshotFixtures)[0]!;
    const client = new ObserverClient("http://runtime", async () => json(200, { ...snap, protocolVersion }));
    await expect(client.snapshot(snap.worldId)).rejects.toMatchObject({
      name: "ObserverProtocolError",
      code: "incompatible_version",
      receivedVersion: protocolVersion,
    });
  });

  it("reads the letters of its world, and checks them", async () => {
    const letter = { id: 1, from: "visitor", words: "Hello", writtenTick: 3 };
    const page = (worldId: string, letters: unknown[]) => new ObserverClient("http://rt", async () => json(200, { worldId, letters }));
    expect(await page("wld_island", [letter]).letters("wld_island")).toEqual([letter]);
    await expect(page("wld_other", [letter]).letters("wld_island")).rejects.toThrow(/world/);
    await expect(page("wld_island", [{ ...letter, words: "" }]).letters("wld_island")).rejects.toBeInstanceOf(ContractValidationError);
  });

  it("posts a letter as JSON, and nothing that is no letter", async () => {
    const sent: [string, RequestInit | undefined][] = [];
    const client = new ObserverClient("http://rt/", async (url, init) => {
      sent.push([String(url), init]);
      return json(201, { id: 4, from: "visitor", words: "Hello", writtenTick: 3 });
    });
    expect((await client.postLetter("wld_island", { words: "Hello" })).id).toBe(4);
    const [url, init] = sent[0]!;
    expect(url).toBe("http://rt/v1/worlds/wld_island/letters");
    expect([init!.method, new Headers(init!.headers).get("content-type"), init!.body]).toEqual(["POST", "application/json", '{"words":"Hello"}']);
    for (const words of ["", "a".repeat(601)]) await expect(client.postLetter("wld_island", { words })).rejects.toBeInstanceOf(ContractValidationError);
    expect(sent).toHaveLength(1);
  });

  it("says that the letter box is full", async () => {
    const client = new ObserverClient("http://rt", async () => json(409, { code: "conflict", message: "the letter box is full" }));
    await expect(client.postLetter("wld_island", { words: "Hello" })).rejects.toMatchObject({ status: 409, error: { code: "conflict" } });
  });

  it("rejects an otherwise valid snapshot of a different world", async () => {
    const snap = Object.values(WorldSnapshotFixtures)[0]!;
    const client = new ObserverClient("http://rt", async () => json(200, snap));
    await expect(client.snapshot("wld_other")).rejects.toThrow(/world/);
  });

  it.each([
    { problem: "page world", patch: { worldId: "wld_other" } },
    { problem: "event world", patch: { events: [{ ...event(1), worldId: "wld_other" }] } },
    { problem: "cursor", patch: { cursor: 0 } },
    { problem: "progress", patch: { events: [], cursor: 0, hasMore: true } },
    { problem: "limit", patch: { events: [event(1), event(2)], cursor: 2 } },
    { problem: "gap", patch: { events: [event(2)], cursor: 2 } },
  ])("rejects an event page with inconsistent $problem", async ({ patch }) => {
    const client = new ObserverClient("http://rt", async () =>
      json(200, { worldId: "wld_island", events: [event(1)], cursor: 1, hasMore: false, ...patch }),
    );
    await expect(client.eventPage("wld_island", 0, 1)).rejects.toThrow();
  });

  it("accepts an empty final page at the requested cursor", async () => {
    const client = new ObserverClient("http://rt", async () =>
      json(200, { worldId: "wld_island", events: [], cursor: 9, hasMore: false }),
    );
    expect(await client.backfill("wld_island", 9)).toEqual([]);
  });

  it.each(["request", "headers"] as const)("times out a backfill stalled after the %s", async (after) => {
    const client = new ObserverClient("http://rt", hanging(after), { readTimeoutMillis: 20 });
    await expect(client.backfill("wld_island", 0)).rejects.toMatchObject({ name: "TimeoutError" });
  }, 1000);

  it("also bounds standalone snapshot and event page reads", async () => {
    const client = new ObserverClient("http://rt", hanging("headers"), { readTimeoutMillis: 20 });
    await expect(client.snapshot("wld_island")).rejects.toMatchObject({ name: "TimeoutError" });
    await expect(client.eventPage("wld_island", 0)).rejects.toMatchObject({ name: "TimeoutError" });
  }, 1000);

  it("uses one deadline across all pages of a backfill", async () => {
    const signals: (AbortSignal | undefined)[] = [];
    const client = new ObserverClient("http://rt", async (_input, init) => {
      signals.push(init?.signal ?? undefined);
      const seq = signals.length;
      return json(200, { worldId: "wld_island", events: [event(seq)], cursor: seq, hasMore: seq < 2 });
    });
    await client.backfill("wld_island", 0);
    expect(signals).toHaveLength(2);
    expect(signals[0]).toBeInstanceOf(AbortSignal);
    expect(signals[1]).toBe(signals[0]);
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

  describe("blocks", () => {
    const EPOCH = "ep_00000000000000000000000001";
    const live = (over: Partial<BlockWorld> = {}): BlockWorld => ({
      ...parse("BlockWorld", structuredClone(tinyJson)),
      worldId: "wld_island",
      epoch: EPOCH,
      ...over,
    });

    it("downloads the full world with no query and an encoded world id", async () => {
      const urls: string[] = [];
      const client = new ObserverClient("http://rt/", async (input) => {
        urls.push(String(input));
        return json(200, live());
      });
      const w = await client.blocks("wld_island", { epoch: EPOCH });
      expect(w.fingerprint).toBe("c28c708d4ca52985");
      // A malformed id is still encoded before it reaches the path (the response is refused).
      await client.blocks("wld_a/b?x", { epoch: EPOCH }).catch(() => undefined);
      expect(urls).toEqual(["http://rt/v1/worlds/wld_island/blocks", "http://rt/v1/worlds/wld_a%2Fb%3Fx/blocks"]);
    });

    it("surfaces ApiErrors through the shared error path", async () => {
      const client = new ObserverClient("http://rt", async () => json(404, { code: "not_found", message: "no world" }));
      const err = await client.blocks("wld_island", { epoch: EPOCH }).catch((e: unknown) => e);
      expect(err).toBeInstanceOf(ObserverHttpError);
      expect((err as ObserverHttpError).status).toBe(404);
      expect((err as ObserverHttpError).error?.code).toBe("not_found");
    });

    it("validates against the BlockWorld contract", async () => {
      const bad = { ...live(), eventCursor: -1 };
      const client = new ObserverClient("http://rt", async () => json(200, bad));
      await expect(client.blocks("wld_island", { epoch: EPOCH })).rejects.toBeInstanceOf(ContractValidationError);
    });

    it("rejects a download for another world", async () => {
      const client = new ObserverClient("http://rt", async () => json(200, live({ worldId: "wld_else" })));
      await expect(client.blocks("wld_island", { epoch: EPOCH })).rejects.toMatchObject({ name: "ObserverBlocksError", reason: "world" });
    });

    it("rejects a download from another epoch, so a late response never becomes the scene", async () => {
      const client = new ObserverClient("http://rt", async () => json(200, live({ epoch: "ep_00000000000000000000000002" })));
      await expect(client.blocks("wld_island", { epoch: EPOCH })).rejects.toMatchObject({ name: "ObserverBlocksError", reason: "epoch" });
    });

    it("requires a live download to carry an epoch, with or without an expected one", async () => {
      const { epoch: _epoch, ...noEpoch } = live();
      const client = new ObserverClient("http://rt", async () => json(200, noEpoch));
      await expect(client.blocks("wld_island", { epoch: EPOCH })).rejects.toMatchObject({ reason: "epoch" });
      await expect(client.blocks("wld_island")).rejects.toMatchObject({ reason: "epoch" });
    });

    it("accepts any epoch when none is expected, and an epoch-less export only for a recording", async () => {
      const client = new ObserverClient("http://rt", async () => json(200, live()));
      expect((await client.blocks("wld_island")).epoch).toBe(EPOCH);
      const { epoch: _epoch, ...exportShape } = live();
      const recording = new ObserverClient("http://rt", async () => json(200, exportShape));
      expect((await recording.blocks("wld_island", { recording: true })).epoch).toBeUndefined();
    });

    it.each(["request", "headers"] as const)("times out a download that hangs after the %s, so the sync's bounded retry runs", async (after) => {
      const client = new ObserverClient("http://rt", hanging(after), { blocksTimeoutMillis: 20 });
      await expect(client.blocks("wld_island", { epoch: EPOCH })).rejects.toThrow(/block download timed out after 20 ms/);
    }, 1000);

    it("gives every download a timeout signal by default", async () => {
      const signals: (AbortSignal | undefined)[] = [];
      const client = new ObserverClient("http://rt", (input, init) => {
        signals.push(init?.signal ?? undefined);
        return Promise.resolve(json(200, live()));
      });
      await client.blocks("wld_island", { epoch: EPOCH });
      expect(signals).toHaveLength(1);
      expect(signals[0]).toBeInstanceOf(AbortSignal);
      expect(signals[0]!.aborted).toBe(false);
    });
  });
});
