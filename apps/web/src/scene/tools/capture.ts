// 0B review capture: screenshots, measured frame times and in-browser stream
// checks (reconnection, revision gap, epoch change, pose interpolation), all
// replayed with the runtime stopped, plus the live page with --live.
//
//   pnpm --filter @symbios/web dev            # in another terminal (127.0.0.1:5173)
//   pnpm --filter @symbios/web capture [--base http://127.0.0.1:5173] [--out assets/captures/0b-review]
//     [--shots a,b,c]   only the named shots
//     [--no-checks]     skip the stream checks
//     [--live]          also check the live page (needs `go run ./cmd/runtime` behind the dev proxy)
// Every requested URL is logged into the report and checked: no page reads the
// retired heightfield (terrain/), a replay never calls the runtime (/v1/), and
// the live page never reads the recorded block export. A violation fails the run.
// A partial run (--shots or --no-checks) needs its own --out, so it never
// overwrites the full review report. --out may be relative to the repo or absolute.
//
// Uses the locally installed Google Chrome through playwright-core, headed so
// WebGL runs on the real GPU (headless Chrome may fall back to a software
// rasteriser and the frame times would mean nothing).
import { mkdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium, type Page } from "playwright-core";

const args = process.argv.slice(2);
const opt = (name: string, def: string) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1]! : def;
};
const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const base = opt("base", "http://127.0.0.1:5173");
const out = resolve(repo, opt("out", "assets/captures/0b-review"));
const VIEWPORT = { width: 1600, height: 900 };
const DPR = 2;

interface Shot {
  name: string;
  query: string;
  settleMs: number;
  /** Optional page action before the shot (e.g. toggle cutaway). */
  act?: string;
  /** Screenshot right after settling, then measure (for short-lived moments). */
  shotFirst?: boolean;
}

const SHOTS: Shot[] = [
  { name: "day-island", query: "stream=day&seek=118&hud=0", settleMs: 7000 },
  { name: "day-island-hud", query: "stream=day&seek=150", settleMs: 7000 },
  { name: "day-home", query: "stream=day&seek=118&view=home&hud=0", settleMs: 6000 },
  // The eat perform runs 87.8–92.4 s into the day stream, facing the camera.
  { name: "day-creature-closeup", query: "stream=day&seek=86&view=creature&hud=0", settleMs: 3500, shotFirst: true },
  { name: "dawn-cabin-cutaway", query: "stream=day&seek=20&view=cabin&hud=0", settleMs: 6000, act: "cutaway" },
  { name: "day-cabin", query: "stream=day&seek=200&view=cabin&hud=0", settleMs: 6000 },
  { name: "day-garden", query: "stream=day&seek=60&view=garden&hud=0", settleMs: 6000 },
  { name: "dusk-pond", query: "stream=day&seek=395&view=pond&hud=0", settleMs: 7000 },
  { name: "night-island", query: "stream=day&seek=470&hud=0", settleMs: 7000 },
  { name: "night-cabin", query: "stream=day&seek=560&view=cabin&hud=0", settleMs: 7000 },
  { name: "map-ortho", query: "stream=day&seek=118&view=map&hud=0", settleMs: 6000 },
  // Points of interest on the 256 m island.
  { name: "day-stones", query: "stream=day&seek=118&view=stones&hud=0", settleMs: 6000 },
  { name: "day-quarry", query: "stream=day&seek=118&view=quarry&hud=0", settleMs: 6000 },
  { name: "day-tower", query: "stream=day&seek=118&view=tower&hud=0", settleMs: 6000 },
  { name: "day-falls", query: "stream=day&seek=118&view=falls&hud=0", settleMs: 6000 },
  { name: "day-headland", query: "stream=day&seek=118&view=headland&hud=0", settleMs: 6000 },
  // Low sun over a long view: the sun's shadow box must reach the far ground.
  { name: "late-headland", query: "stream=day&seek=285&view=headland&hud=0", settleMs: 6000 },
  { name: "day-wreck", query: "stream=day&seek=118&view=wreck&hud=0", settleMs: 6000 },
  { name: "night-glade", query: "stream=day&seek=470&view=glade&hud=0", settleMs: 7000 },
];

// --shots a,b,c runs only the named shots; --no-checks skips the stream checks.
const wanted = opt("shots", "");
const runChecks = !args.includes("--no-checks");
const selected = wanted ? wanted.split(",").map((n) => SHOTS.find((s) => s.name === n) ?? unknownShot(n)) : SHOTS;
if ((wanted || !runChecks) && !args.includes("--out")) {
  console.error("--shots and --no-checks make a partial run: pass --out <dir> so the full review report is not overwritten");
  process.exit(2);
}
mkdirSync(out, { recursive: true });
function unknownShot(name: string): never {
  console.error(`unknown shot "${name}"; valid: ${SHOTS.map((s) => s.name).join(", ")}`);
  process.exit(2);
}

let visitedAt = 0;
/** Waits for the scene to draw an accepted baseline; returns milliseconds since the page was opened. */
async function ready(page: Page, timeout = 30_000): Promise<number> {
  await page.waitForFunction(() => window.symbios?.ready === true, undefined, { timeout, polling: 50 });
  return Math.round(performance.now() - visitedAt);
}

/** Waits for the stream and block sync to be attached (the replay clock starts with the loop). */
async function attached(page: Page): Promise<void> {
  await page.waitForFunction(() => window.symbios !== undefined, undefined, { timeout: 30_000, polling: 20 });
}

async function metrics(page: Page): Promise<unknown> {
  return page.evaluate(() => {
    const s = window.symbios!;
    return s.scene.metrics.snapshot(s.scene.renderer);
  });
}

/** Samples the creature's visual pose every animation frame for `ms`. */
async function track(page: Page, ms: number, during?: string): Promise<{ frames: number; maxStep: number; maxStepAt: number; maxStepDt: number; maxSpeed: number; maxStepReady: number; phases: string[]; resyncs: number; backfills: number; decisions: string[] }> {
  return page.evaluate(
    async ([ms, during]) => {
      const s = window.symbios!;
      const phases: string[] = [];
      let last: { x: number; z: number } | undefined;
      let maxStep = 0;
      let maxStepAt = 0;
      let maxStepDt = 0;
      let maxSpeed = 0;
      // Steps once the scene is ready: the block download and first meshing stall the main thread.
      let maxStepReady = 0;
      let prevT = performance.now();
      let frames = 0;
      const t0 = performance.now();
      if (during === "drop") {
        // Only a replay has a socket to drop.
        const t = s.transport;
        if (s.mode !== "replay" || !("disconnect" in t)) throw new Error("drop needs the replay transport");
        t.disconnect(performance.now());
        s.driver.disconnected("socket closed (capture)");
        setTimeout(() => t.reconnect(performance.now(), s.driver.resumeParams(), true), ms / 3);
      }
      await new Promise<void>((resolve) => {
        const f = () => {
          const v = s.scene.interp.visuals.get("ent_000001");
          const now = performance.now();
          const dt = now - prevT;
          prevT = now;
          if (v) {
            if (last) {
              const step = Math.hypot(v.x - last.x, v.z - last.z);
              if (step > maxStep) {
                maxStep = step;
                maxStepAt = now - t0;
                maxStepDt = dt;
              }
              if (dt > 0) maxSpeed = Math.max(maxSpeed, step / (dt / 1000));
              if (s.ready) maxStepReady = Math.max(maxStepReady, step);
            }
            last = { x: v.x, z: v.z };
          }
          const ph = s.driver.info.phase;
          if (phases.at(-1) !== ph) phases.push(ph);
          frames++;
          if (performance.now() - t0 < ms) requestAnimationFrame(f);
          else resolve();
        };
        requestAnimationFrame(f);
      });
      return { frames, maxStep, maxStepAt, maxStepDt, maxSpeed, maxStepReady, phases, resyncs: s.driver.info.resyncCount, backfills: s.driver.info.backfillCount, decisions: s.driver.decisions.slice(-12).map((d) => JSON.stringify(d)) };
    },
    [ms, during] as const,
  );
}

const browser = await chromium.launch({ channel: "chrome", headless: false, args: ["--hide-scrollbars", "--disable-background-timer-throttling"] });
const ctx = await browser.newContext({ viewport: VIEWPORT, deviceScaleFactor: DPR });
const page = await ctx.newPage();
const errors: string[] = [];
page.on("pageerror", (e) => errors.push(String(e)));
page.on("console", (m) => {
  if (m.type() === "error") errors.push(m.text());
});
// Every request, with the page query it was made for.
let pageQuery = "";
const requests: { page: string; url: string }[] = [];
page.on("request", (r) => requests.push({ page: pageQuery, url: r.url() }));
const visit = async (query: string): Promise<void> => {
  pageQuery = query;
  visitedAt = performance.now();
  await page.goto(`${base}/?${query}`);
};

const report: Record<string, unknown> = { base, viewport: VIEWPORT, deviceScaleFactor: DPR, capturedAt: new Date().toISOString(), shots: {}, checks: {} };

// Warm-up load so the first measured shot does not pay for cold caches and
// first-time shader compilation.
await visit(`stream=day&hud=0&dpr=${DPR}`);
await ready(page);
await page.waitForTimeout(3000);

for (const s of selected) {
  await visit(`${s.query}&dpr=${DPR}`);
  const readyMillis = await ready(page);
  if (s.act === "cutaway") await page.keyboard.press("c");
  await page.waitForTimeout(s.settleMs);
  const shot = () => page.screenshot({ path: join(out, `${s.name}.jpg`), type: "jpeg", quality: 88 });
  if (s.shotFirst) await shot();
  // Fresh metrics window: reset by waiting a full ring (the ring keeps the last 240 frames).
  await page.waitForTimeout(4200);
  const m = await metrics(page);
  if (!s.shotFirst) await shot();
  (report.shots as Record<string, unknown>)[s.name] = { query: s.query, readyMillis, metrics: m };
  console.log(`${s.name}: ready in ${readyMillis} ms; ${JSON.stringify(m)}`);
}

// ---- stream checks in the real browser loop
const checks = report.checks as Record<string, unknown>;
if (runChecks) for (const stream of ["revision-gap", "epoch-change", "island-walk"]) {
  // Short fixtures reach their resync while the island is still meshed: track from the first frame.
  await visit(`stream=${stream}&view=creature&dpr=1`);
  await attached(page);
  const r = await track(page, 14_000);
  const readyMillis = await ready(page);
  const blocks = await page.evaluate(() => ({ sync: window.symbios!.sync.status, epoch: window.symbios!.driver.info.epoch, groundEpoch: window.symbios!.scene.ground?.store.epoch }));
  checks[stream] = { ...r, readyMillis, blocks };
  console.log(`${stream}: ${JSON.stringify(r)}`);
}
if (runChecks) {
  await visit(`stream=day&seek=60&view=creature&dpr=1`);
  await ready(page);
  await page.waitForTimeout(3000);
  const drop = await track(page, 9000, "drop");
  checks["day-drop-reconnect"] = drop;
  console.log(`day-drop-reconnect: ${JSON.stringify(drop)}`);
}

if (args.includes("--live")) {
  // The default page: the live observer, through the dev server's /v1 proxy.
  await visit("hud=0&dpr=1");
  const readyMillis = await ready(page, 90_000);
  await page.waitForTimeout(3000);
  await page.screenshot({ path: join(out, "live-island.jpg"), type: "jpeg", quality: 88 });
  const live = await page.evaluate(() => {
    const s = window.symbios!;
    const t = s.transport;
    return {
      mode: s.mode,
      ready: s.ready,
      phase: s.driver.info.phase,
      epoch: s.driver.info.epoch,
      eventCursor: s.driver.info.eventCursor,
      blocks: s.sync.status,
      poll: "status" in t ? t.status : undefined,
      error: s.scene.error,
      banner: document.querySelector("#scene-status")?.textContent ?? "",
    };
  });
  Object.assign(live, { readyMillis });
  checks.live = live;
  console.log(`live: ${JSON.stringify(live)}`);
}

// ---- requested URLs
const violations: string[] = [];
for (const { page: q, url } of requests) {
  const path = new URL(url).pathname;
  const replayed = /(^|&)stream=/.test(q);
  if (path.includes("/terrain/")) violations.push(`${q}: heightfield request ${url}`);
  if (replayed && path.startsWith("/v1/")) violations.push(`${q}: replay called the runtime ${url}`);
  if (!replayed && path.endsWith("/world/island.blocks.json.gz")) violations.push(`${q}: live page read the recorded export ${url}`);
}
report.requests = requests;
report.requestViolations = violations;
for (const v of violations) console.error(`request violation: ${v}`);

report.errors = errors;
report.renderer = await page.evaluate(() => window.symbios!.scene.metrics.snapshot(window.symbios!.scene.renderer).renderer);
writeFileSync(join(out, "report.json"), `${JSON.stringify(report, null, 2)}\n`);
console.log(`wrote ${out}/report.json; ${errors.length} page errors; ${requests.length} requests, ${violations.length} violations`);
await browser.close();
if (violations.length > 0) process.exit(1);
