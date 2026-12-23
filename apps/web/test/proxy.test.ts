import { createServer as createHttp, type IncomingHttpHeaders, request, type Server } from "node:http";
import type { AddressInfo } from "node:net";
import { createServer, type ViteDevServer } from "vite";
import { afterAll, beforeAll, expect, it, vi } from "vitest";

// The dev server stands between the page and the runtime. A letter must reach the runtime as the browser
// sent it, with everything by which the runtime tells its own page from another site's.

let runtime: Server, vite: ViteDevServer, port: number;
const got: { method: string | undefined; url: string | undefined; headers: IncomingHttpHeaders; body: string }[] = [];

beforeAll(async () => {
  runtime = createHttp((req, res) => {
    let body = "";
    req.on("data", (c: Buffer) => { body += c.toString(); });
    req.on("end", () => {
      got.push({ method: req.method, url: req.url, headers: req.headers, body });
      res.writeHead(409, { "content-type": "application/json" }).end('{"code":"conflict","message":"the letter box is full"}');
    });
  });
  await new Promise<void>((ready) => runtime.listen(0, "127.0.0.1", ready));
  vi.stubEnv("SYMBIOS_RUNTIME_URL", `http://127.0.0.1:${(runtime.address() as AddressInfo).port}`);
  const { default: config } = await import("../vite.config.ts");
  vite = await createServer({ configFile: false, logLevel: "silent", optimizeDeps: { noDiscovery: true }, server: { ...config.server, port: 0, strictPort: false, hmr: false, watch: null } });
  await vite.listen();
  port = (vite.httpServer!.address() as AddressInfo).port;
});
afterAll(async () => {
  vi.unstubAllEnvs();
  await vite?.close();
  runtime?.close();
});

it.each(["same-origin", "cross-site"])("hands a %s letter on to the runtime as it came", async (site) => {
  const headers = { "content-type": "application/json", origin: site === "same-origin" ? `http://127.0.0.1:${port}` : "http://evil.example", "sec-fetch-site": site };
  const answer = await new Promise<{ status: number | undefined; body: string }>((done, fail) => {
    const req = request({ host: "127.0.0.1", port, path: "/v1/worlds/wld_island/letters", method: "POST", headers }, (res) => {
      let body = "";
      res.on("data", (c: Buffer) => { body += c.toString(); });
      res.on("end", () => done({ status: res.statusCode, body }));
    });
    req.on("error", fail);
    req.end('{"words":"Hello"}');
  });
  expect(answer).toEqual({ status: 409, body: '{"code":"conflict","message":"the letter box is full"}' });
  expect(got.at(-1)).toMatchObject({ method: "POST", url: "/v1/worlds/wld_island/letters", body: '{"words":"Hello"}', headers: { ...headers, host: `127.0.0.1:${port}` } });
});
