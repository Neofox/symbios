import { createHash, timingSafeEqual } from "node:crypto";
import { createServer, type IncomingMessage, type Server, type ServerResponse } from "node:http";
import {
  type ApiError,
  CURRENT_PROTOCOL_VERSION,
  type DecisionRequest,
  type DecisionResult,
  type ErrorCode,
  validate,
} from "@symbios/contracts";
import type { MindProvider } from "./provider.ts";

export const MAX_BODY_BYTES = 1 << 20;

export interface MindServerOptions {
  provider: MindProvider;
  /** Shared secret the runtime sends as a bearer token. Required. */
  token: string;
  log?: (level: "info" | "warn" | "error", msg: string, fields?: Record<string, unknown>) => void;
}

class HttpError extends Error {
  readonly status: number;
  readonly code: ErrorCode;
  constructor(status: number, code: ErrorCode, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

function digest(s: string): Buffer {
  return createHash("sha256").update(s).digest();
}

function send(res: ServerResponse, status: number, body: unknown): void {
  const text = JSON.stringify(body);
  res.writeHead(status, {
    "content-type": "application/json",
    "content-length": Buffer.byteLength(text),
  });
  res.end(text);
}

async function readBody(req: IncomingMessage): Promise<string> {
  const chunks: Buffer[] = [];
  let size = 0;
  for await (const chunk of req as AsyncIterable<Buffer>) {
    size += chunk.length;
    if (size > MAX_BODY_BYTES) throw new HttpError(413, "bad_request", "request body too large");
    chunks.push(chunk);
  }
  return new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(Buffer.concat(chunks));
}

/**
 * The mind's HTTP surface: POST /v1/decisions (bearer auth) and GET /healthz.
 * Requests and results are validated against the contracts on both sides of
 * the provider; a provider that produces an invalid result is a 500.
 */
export function createMindServer(opts: MindServerOptions): Server {
  if (opts.token.length < 24) throw new Error("mind token must be at least 24 characters");
  const want = digest(opts.token);
  const log = opts.log ?? (() => {});

  const server = createServer(async (req, res) => {
    res.setHeader("cache-control", "no-store");
    res.setHeader("x-content-type-options", "nosniff");
    res.setHeader("referrer-policy", "no-referrer");
    try {
      const url = new URL(req.url ?? "/", "http://mind.invalid");
      if (url.pathname === "/healthz" && req.method === "GET") {
        res.writeHead(200, { "content-type": "text/plain; charset=utf-8" }).end("ok\n");
        return;
      }
      if (url.pathname !== "/v1/decisions") throw new HttpError(404, "not_found", "no such endpoint");
      if (req.method !== "POST") throw new HttpError(405, "bad_request", "method not allowed");

      const auth = req.headers.authorization ?? "";
      const have = digest(auth.startsWith("Bearer ") ? auth.slice(7) : "");
      if (!auth.startsWith("Bearer ") || !timingSafeEqual(want, have)) {
        throw new HttpError(401, "unauthorized", "missing or invalid token");
      }
      const mediaType = req.headers["content-type"]?.split(";", 1)[0]?.trim().toLowerCase();
      if (mediaType !== "application/json") {
        throw new HttpError(415, "bad_request", "content-type must be application/json");
      }

      let raw: unknown;
      try {
        raw = JSON.parse(await readBody(req));
      } catch (e) {
        if (e instanceof HttpError) throw e;
        throw new HttpError(400, "bad_request", "body is not JSON");
      }
      if (
        raw !== null &&
        typeof raw === "object" &&
        "protocolVersion" in raw &&
        raw.protocolVersion !== CURRENT_PROTOCOL_VERSION
      ) {
        throw new HttpError(400, "incompatible_version", `mind speaks ${CURRENT_PROTOCOL_VERSION}`);
      }
      const parsed = validate("DecisionRequest", raw);
      if (!parsed.ok) {
        throw new HttpError(400, "invalid_contract", `DecisionRequest: ${parsed.issues[0]?.path || "/"} ${parsed.issues[0]?.message ?? ""}`);
      }
      const request = parsed.value as DecisionRequest;

      const abort = new AbortController();
      res.on("close", () => {
        if (!res.writableFinished) abort.abort();
      });
      const result: DecisionResult = await opts.provider.decide(request, abort.signal);
      const checked = validate("DecisionResult", result);
      if (!checked.ok) {
        log("error", "provider produced an invalid DecisionResult", { issues: checked.issues.slice(0, 5) });
        throw new HttpError(500, "internal", "provider produced an invalid result");
      }
      log("info", "decision", {
        requestId: request.requestId,
        outcome: result.outcome,
        provider: result.provider,
        attempts: result.usage.attempts.length,
      });
      send(res, 200, result);
    } catch (e) {
      const err = e instanceof HttpError ? e : new HttpError(500, "internal", "internal error");
      // Provider exceptions can include prompts or model output.
      if (!(e instanceof HttpError)) log("error", "unhandled decision error");
      const body: ApiError = { code: err.code, message: err.message };
      if (!res.headersSent) send(res, err.status, body);
      else res.destroy();
    }
  });
  server.headersTimeout = 10_000;
  server.requestTimeout = 60_000;
  return server;
}
