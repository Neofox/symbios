import {
  type ApiError,
  ContractValidationError,
  CURRENT_PROTOCOL_VERSION,
  type EventPage,
  parse,
  type WorldEvent,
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

/**
 * Read-only observer client for the runtime's HTTP surface. Every response is
 * validated against its contract; the observer never trusts shape by type
 * assertion. The WebSocket stream (Wave 1D) feeds StreamTracker; this client
 * covers the snapshot and backfill paths StreamTracker asks for.
 */
export class ObserverClient {
  readonly #base: string;
  readonly #fetch: typeof fetch;

  constructor(baseUrl: string, fetchImpl: typeof fetch = fetch) {
    this.#base = baseUrl.replace(/\/+$/, "");
    this.#fetch = fetchImpl;
  }

  async #get(path: string): Promise<unknown> {
    const res = await this.#fetch(`${this.#base}${path}`, { headers: { accept: "application/json" } });
    const body: unknown = await res.json().catch(() => undefined);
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
    return parse("WorldSnapshot", body);
  }

  async eventPage(worldId: string, after: number, limit = 100): Promise<EventPage> {
    return parse("EventPage", await this.#get(`/v1/worlds/${encodeURIComponent(worldId)}/events?after=${after}&limit=${limit}`));
  }

  /**
   * Fetches every durable event after `after`, checking the gapless seq
   * invariant across pages. A 409 means the cursor belongs to another log:
   * the caller must discard state and take a fresh snapshot.
   */
  async backfill(worldId: string, after: number, maxPages = 50): Promise<WorldEvent[]> {
    const out: WorldEvent[] = [];
    let cursor = after;
    for (let page = 0; page < maxPages; page++) {
      const p = await this.eventPage(worldId, cursor);
      for (const e of p.events) {
        if (e.seq !== cursor + 1) throw new Error(`event gap: expected seq ${cursor + 1}, got ${e.seq}`);
        out.push(e);
        cursor = e.seq;
      }
      if (!p.hasMore) return out;
    }
    throw new Error(`backfill exceeded ${maxPages} pages`);
  }
}
