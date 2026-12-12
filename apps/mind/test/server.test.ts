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

async function post(body: string, token = TOKEN) {
  const res = await fetch(`${base}/v1/decisions`, {
    method: "POST",
    headers: { "content-type": "application/json", authorization: `Bearer ${token}` },
    body,
  });
  return { status: res.status, json: (await res.json()) as unknown };
}

describe("mind HTTP server", () => {
  it("serves a valid DecisionResult for a valid request", async () => {
    const { status, json } = await post(JSON.stringify(request("rule-based-no-budget")));
    expect(status).toBe(200);
    expect(validate("DecisionResult", json).ok).toBe(true);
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
