import type { AddressInfo } from "node:net";
import { validate } from "@symbios/contracts";
import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { MindRouter } from "../src/provider.ts";
import { RuleBasedMindProvider } from "../src/rule-based.ts";
import { createMindServer, MAX_BODY_BYTES } from "../src/server.ts";
import { request } from "./helpers.ts";

const TOKEN = "test-token-0123456789abcdef";
const provider = new MindRouter(new RuleBasedMindProvider());
const log = vi.fn();
const server = createMindServer({ provider, token: TOKEN, log });
let base = "";

beforeAll(async () => {
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  base = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
});
afterAll(() => new Promise<void>((resolve) => server.close(() => resolve())));

async function post(body: string | Buffer, token = TOKEN, contentType = "application/json") {
  const res = await fetch(`${base}/v1/decisions`, {
    method: "POST",
    headers: { "content-type": contentType, authorization: `Bearer ${token}` },
    body,
  });
  return { status: res.status, headers: res.headers, json: (await res.json()) as unknown };
}

describe("mind HTTP server", () => {
  it("serves a valid DecisionResult for a valid request", async () => {
    const { status, json } = await post(JSON.stringify(request("rule-based-no-budget")));
    expect(status).toBe(200);
    expect(validate("DecisionResult", json).ok).toBe(true);
  });

  it("applies the response policy to health, decision and error replies", async () => {
    const health = await fetch(`${base}/healthz`);
    expect(await health.text()).toBe("ok\n");
    const ok = await post(JSON.stringify(request("rule-based-no-budget")));
    const bad = await post("{}");
    for (const { headers } of [health, ok, bad]) {
      expect(headers.get("cache-control")).toBe("no-store");
      expect(headers.get("x-content-type-options")).toBe("nosniff");
      expect(headers.get("referrer-policy")).toBe("no-referrer");
    }
  });

  it("matches the JSON media type exactly, ignoring case and parameters", async () => {
    const body = JSON.stringify(request("rule-based-no-budget"));
    expect((await post(body, TOKEN, "application/json-patch+json")).status).toBe(415);
    expect((await post(body, TOKEN, "Application/JSON; charset=utf-8")).status).toBe(200);
  });

  it("rejects invalid UTF-8 inside an otherwise valid request", async () => {
    const req = request("rule-based-no-budget");
    req.identity.name = "utf8-sentinel";
    const body = Buffer.from(JSON.stringify(req));
    body[body.indexOf(req.identity.name)] = 0xff;
    const res = await post(body);
    expect(res.status).toBe(400);
    expect(res.json).toMatchObject({ code: "bad_request" });
  });

  it("rejects bad tokens, bad bodies, wrong versions and oversize bodies with ApiErrors", async () => {
    const cases: [Promise<{ status: number; json: unknown }>, number, string][] = [
      [post("{}", "wrong-token-0123456789abcdef"), 401, "unauthorized"],
      [post("{nope"), 400, "bad_request"],
      [post(JSON.stringify({ requestId: "x" })), 400, "invalid_contract"],
      [post(JSON.stringify({ ...request("rule-based-no-budget"), protocolVersion: "2.1.0" })), 400, "incompatible_version"],
      [post("x".repeat(MAX_BODY_BYTES + 1)), 413, "bad_request"],
    ];
    for (const [p, status, code] of cases) {
      const res = await p;
      expect(res.status).toBe(status);
      expect(validate("ApiError", res.json).ok).toBe(true);
      expect((res.json as { code: string }).code).toBe(code);
    }
  });

  it("keeps unexpected provider exception text out of logs and replies", async () => {
    const sentinel = "synthetic-private-provider-text";
    const decide = vi.spyOn(provider, "decide").mockRejectedValueOnce(new Error(sentinel));
    log.mockClear();
    try {
      const { status, json } = await post(JSON.stringify(request("rule-based-no-budget")));
      expect(status).toBe(500);
      expect(json).toEqual({ code: "internal", message: "internal error" });
      expect(log.mock.calls[0]?.[0]).toBe("error");
      expect(JSON.stringify(log.mock.calls)).not.toContain(sentinel);
    } finally {
      decide.mockRestore();
    }
  });

  it("refuses short tokens at construction", () => {
    expect(() => createMindServer({ provider: new RuleBasedMindProvider(), token: "short" })).toThrow();
  });
});
