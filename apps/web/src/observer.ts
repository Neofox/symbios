import {
  type ApiError,
  type BlockWorld,
  type CreaturePanel,
  ContractValidationError,
  CURRENT_PROTOCOL_VERSION,
  type Epoch,
  type EventPage,
  type Letter,
  type NewLetter,
  parse,
  type WorldEvent,
  type WorldId,
  type WorldSnapshot,
} from "@symbios/contracts";

export class ObserverHttpError extends Error {
  readonly status: number;
  readonly error: ApiError | undefined;
  constructor(status: number, error: ApiError | undefined) {
    super(error ? `${status} ${error.code}: ${error.message}` : `HTTP ${status}`);
    this.name = "ObserverHttpError";
    this.status = status;
    this.error = error;
  }
}

export class ObserverProtocolError extends Error {
  readonly code = "incompatible_version";
  readonly receivedVersion: string;

  constructor(receivedVersion: string) {
    super(`This observer requires protocol ${CURRENT_PROTOCOL_VERSION}. Reload the observer from the running Symbios release.`);
    this.name = "ObserverProtocolError";
    this.receivedVersion = receivedVersion;
  }
}

/** A block download that is not the one the caller asked for. */
export class ObserverBlocksError extends Error {
  readonly reason: "world" | "epoch";

  constructor(reason: "world" | "epoch", message: string) {
    super(message);
    this.name = "ObserverBlocksError";
    this.reason = reason;
  }
}

/**
 * What a block download must belong to. A live download names the epoch the observer holds, or
 * none yet (any epoch, but it must carry one). A fixture or exported world has no epoch, and the
 * caller says so with `recording`.
 */
export type BlocksExpectation = { readonly epoch: Epoch } | { readonly recording: true };

/**
 * Observer client for the runtime's HTTP surface. It reads, and posts nothing but a visitor's letters. Every response is
 * validated against its contract; the observer never trusts shape by type
 * assertion. The WebSocket stream (Wave 1D) feeds StreamTracker; this client
 * covers the snapshot and backfill paths StreamTracker asks for.
 */
export interface ObserverClientOptions {
  /** Deadline for a snapshot, an event page or an entire paged backfill, including body reads. */
  readonly readTimeoutMillis?: number;
  /**
   * How long a `/blocks` download may take, response body included, before it fails (and the
   * block sync's bounded retry takes over). The island is about 1 MB compressed; the default,
   * 30 s, covers it on a slow LAN.
   */
  readonly blocksTimeoutMillis?: number;
}

export const DEFAULT_BLOCKS_TIMEOUT_MILLIS = 30_000;
const DEFAULT_READ_TIMEOUT_MILLIS = 30_000;
const EVENT_PAGE_SIZE = 100;

export class ObserverClient {
  readonly #base: string;
  readonly #fetch: typeof fetch;
  readonly #blocksTimeoutMillis: number;
  readonly #readTimeoutMillis: number;

  // The default calls the global fetch unbound: a browser's fetch throws "Illegal invocation" when
  // called as a method of another object.
  constructor(baseUrl: string, fetchImpl: typeof fetch = (input, init) => fetch(input, init), options: ObserverClientOptions = {}) {
    this.#base = baseUrl.replace(/\/+$/, "");
    this.#fetch = fetchImpl;
    this.#blocksTimeoutMillis = options.blocksTimeoutMillis ?? DEFAULT_BLOCKS_TIMEOUT_MILLIS;
    this.#readTimeoutMillis = options.readTimeoutMillis ?? DEFAULT_READ_TIMEOUT_MILLIS;
  }

  #get(path: string, signal = AbortSignal.timeout(this.#readTimeoutMillis)): Promise<unknown> {
    return this.#ask(path, { headers: { accept: "application/json" }, signal });
  }

  async #ask(path: string, init: RequestInit & { signal: AbortSignal }): Promise<unknown> {
    const { signal } = init;
    const res = await this.#fetch(`${this.#base}${path}`, init);
    // A body that is not JSON reads as undefined; an aborted body read is the abort, not that.
    const body: unknown = await res.json().catch(() => {
      signal.throwIfAborted();
      return undefined;
    });
    if (!res.ok) {
      let err: ApiError | undefined;
      try {
        err = parse("ApiError", body);
      } catch (e) {
        if (!(e instanceof ContractValidationError)) throw e;
      }
      throw new ObserverHttpError(res.status, err);
    }
    return body;
  }

  async snapshot(worldId: string): Promise<WorldSnapshot> {
    const body = await this.#get(`/v1/worlds/${encodeURIComponent(worldId)}/snapshot`);
    // A different release can have a different shape. Inspect its version
    // before attempting to decode it with this release's schema.
    if (
      typeof body === "object" && body !== null &&
      "protocolVersion" in body && typeof body.protocolVersion === "string" &&
      body.protocolVersion !== CURRENT_PROTOCOL_VERSION
    ) {
      throw new ObserverProtocolError(body.protocolVersion);
    }
    const snapshot = parse("WorldSnapshot", body);
    if (snapshot.worldId !== worldId) throw new Error(`snapshot for wrong world: expected ${worldId}, got ${snapshot.worldId}`);
    return snapshot;
  }

  /** What the creature's mind shows of itself, or undefined in a world that a script drives. */
  async creaturePanel(worldId: string, creatureId: string): Promise<CreaturePanel | undefined> {
    const path = `/v1/worlds/${encodeURIComponent(worldId)}/creatures/${encodeURIComponent(creatureId)}/panel`;
    try {
      const panel = parse("CreaturePanel", await this.#get(path));
      if (panel.creatureId !== creatureId) throw new Error(`panel of ${panel.creatureId}, expected ${creatureId}`);
      return panel;
    } catch (e) {
      if (e instanceof ObserverHttpError && e.status === 404) return undefined;
      throw e;
    }
  }

  /** The letters that the world still keeps, oldest first. */
  async letters(worldId: string): Promise<Letter[]> {
    const page = parse("LetterPage", await this.#get(`/v1/worlds/${encodeURIComponent(worldId)}/letters`));
    if (page.worldId !== worldId) throw new Error(`letters of another world: expected ${worldId}, got ${page.worldId}`);
    return page.letters;
  }

  /**
   * Puts a visitor's letter into the letter box and returns it as the world keeps it. The world refuses
   * it with a status of 409 while too many wait to be read. Without an answer it may have arrived.
   */
  async postLetter(worldId: string, letter: NewLetter): Promise<Letter> {
    return parse("Letter", await this.#ask(`/v1/worlds/${encodeURIComponent(worldId)}/letters`, {
      method: "POST",
      headers: { accept: "application/json", "content-type": "application/json" },
      body: JSON.stringify(parse("NewLetter", letter)),
      signal: AbortSignal.timeout(this.#readTimeoutMillis),
    }));
  }

  async eventPage(worldId: string, after: number, limit = EVENT_PAGE_SIZE, signal?: AbortSignal): Promise<EventPage> {
    const path = `/v1/worlds/${encodeURIComponent(worldId)}/events?after=${after}&limit=${limit}`;
    const page = parse("EventPage", await this.#get(path, signal));
    if (page.worldId !== worldId) throw new Error(`event page for wrong world: expected ${worldId}, got ${page.worldId}`);
    if (page.events.length > limit) throw new Error(`event page exceeds requested limit of ${limit}`);
    if (page.hasMore && !page.events.length) throw new Error("empty event page with hasMore");
    let cursor = after;
    for (const event of page.events) {
      if (event.worldId !== worldId) throw new Error(`event for wrong world: expected ${worldId}, got ${event.worldId}`);
      if (event.seq !== cursor + 1) throw new Error(`event gap: expected seq ${cursor + 1}, got ${event.seq}`);
      cursor = event.seq;
    }
    if (page.cursor !== cursor) throw new Error(`event page cursor: expected ${cursor}, got ${page.cursor}`);
    return page;
  }

  /**
   * Fetches every durable event after `after`, checking the gapless seq
   * invariant across pages. A 409 means the cursor belongs to another log:
   * the caller must discard state and take a fresh snapshot.
   */
  async backfill(worldId: string, after: number, maxPages = 50): Promise<WorldEvent[]> {
    // Live events queue behind this request until it succeeds or the driver retries.
    const signal = AbortSignal.timeout(this.#readTimeoutMillis);
    const out: WorldEvent[] = [];
    let cursor = after;
    for (let page = 0; page < maxPages; page++) {
      const p = await this.eventPage(worldId, cursor, EVENT_PAGE_SIZE, signal);
      out.push(...p.events);
      cursor = p.cursor;
      if (!p.hasMore) return out;
    }
    throw new Error(`backfill exceeded ${maxPages} pages`);
  }

  /**
   * Downloads the whole block world (never `?chunks=`) and validates it against the contract. The
   * response must be for `worldId`, and a live download must carry the expected epoch. This checks
   * the shape and identity only: BlockStore.fromFull verifies the content before anything is
   * published. A download that has not finished, body included, after `blocksTimeoutMillis` is
   * aborted and rejects, so a hung request never holds the sync's recovery.
   */
  async blocks(worldId: WorldId, expect?: BlocksExpectation): Promise<BlockWorld> {
    // User Timing for the scene's load profile (scene/timing.ts names its spans the same way).
    const start = performance.now();
    const signal = AbortSignal.timeout(this.#blocksTimeoutMillis);
    let body: unknown;
    try {
      body = await this.#get(`/v1/worlds/${encodeURIComponent(worldId)}/blocks`, signal);
    } catch (e) {
      if (signal.aborted) throw new Error(`block download timed out after ${this.#blocksTimeoutMillis} ms`, { cause: e });
      throw e;
    }
    const fetched = performance.now();
    const world = parse("BlockWorld", body);
    performance.measure("symbios:blocks fetch", { start, end: fetched });
    performance.measure("symbios:blocks schema", { start: fetched, end: performance.now() });
    if (world.worldId !== worldId) {
      throw new ObserverBlocksError("world", `block download is for ${world.worldId}, expected ${worldId}`);
    }
    if (expect !== undefined && "recording" in expect) return world;
    if (world.epoch === undefined) {
      throw new ObserverBlocksError("epoch", "a live block download must carry an epoch");
    }
    if (expect !== undefined && world.epoch !== expect.epoch) {
      throw new ObserverBlocksError("epoch", `block download is from epoch ${world.epoch}, expected ${expect.epoch}`);
    }
    return world;
  }
}
