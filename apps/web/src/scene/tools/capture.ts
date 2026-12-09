// 0B review capture: screenshots, measured frame times and in-browser stream
// checks (reconnection, revision gap, epoch change, pose interpolation), all
// replayed with the runtime stopped, plus the live page with --live.
//
//   pnpm --filter @symbios/web dev            # in another terminal (127.0.0.1:5173)
//   pnpm --filter @symbios/web capture [--base http://127.0.0.1:5173] [--out assets/captures/0b-review]
//     [--shots a,b,c]   only the named shots
//     [--no-checks]     skip the stream checks
//     [--window-position x,y]  open the window on a given display (fixes the refresh rate)
//     [--edit]          time a block edit at render-region corners (part of the checks; this runs it alone)
//     [--live]          also check the live page (needs `go run ./cmd/runtime` behind the dev proxy),
//                       and that a stalled socket turns the page stale within 2.5 heartbeats
// Every requested URL is logged into the report and checked: no page reads the
// retired heightfield (terrain/), a replay never calls the runtime (/v1/), and
// the live page never reads the recorded block export. A violation fails the run.
// So does a stream check's pose step over the interpolator's speed cap (measured
// around the scene's own interp.update, with the frame dt the scene passed it).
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

interface Tracked {
  frames: number;
  /** Largest per-frame step of the creature's visual pose (m), with the scene's frame dt and its cap. */
  maxStep: number;
  maxStepAt: number;
  maxStepDtMs: number;
  maxStepCap: number;
  /** Largest step over its cap, max(minCorrectionSpeed, factor × speed) × dt; at most 1 unless snapped. */
  maxStepRatio: number;
  /** Documented snaps (stream/interpolation.ts): a jump beyond snapDistanceMeters, or a frame with dt 0. */
  snaps: number;
  /** Steps over the cap that are not snaps. Any fails the run. */
  stepViolations: string[];
  phases: string[];
  resyncs: number;
  backfills: number;
  decisions: string[];
}

/**
 * Tracks the creature's visual pose for `ms`. Each step runs from the pose after the previous
 * interp.update call to the pose after this one, so a pose written between calls (a visual
 * deleted and recreated, a snapshot) counts too. It is checked against the interpolator's speed
 * cap at the frame dt the scene passed this call. `during: "nudge"` moves the visual 0.5 m
 * between two calls, a teleport the check must report.
 */
async function track(page: Page, ms: number, during?: string): Promise<Tracked> {
  return page.evaluate(
    async ([ms, during]) => {
      const s = window.symbios!;
      const id = "ent_000001";
      const phases: string[] = [];
      let maxStep = 0;
      let maxStepAt = 0;
      let maxStepDtMs = 0;
      let maxStepCap = 0;
      let maxStepRatio = 0;
      let snaps = 0;
      const stepViolations: string[] = [];
      let frames = 0;
      const t0 = performance.now();
      const interp = s.scene.interp;
      const o = interp.opts;
      const update = interp.update;
      // The pose after the previous call; kept while the visual is missing, so a reappearance is a step.
      let last: { x: number; y: number; z: number } | undefined;
      interp.update = (wallMillis: number, dtMillis: number) => {
        update.call(interp, wallMillis, dtMillis);
        const v = interp.visuals.get(id);
        if (!v) return;
        const p = last;
        last = { x: v.x, y: v.y, z: v.z };
        if (!p) return;
        // As PoseInterpolator.update: the step is 3D, the dt clamped to [0, 250] ms.
        const step = Math.hypot(v.x - p.x, v.y - p.y, v.z - p.z);
        const dtMs = Math.max(0, Math.min(dtMillis, 250));
        const cap = (Math.max(o.minCorrectionSpeed, v.speed * o.correctionSpeedFactor) * dtMs) / 1000;
        if (step > cap + 1e-9) {
          if (dtMs === 0 || step > o.snapDistanceMeters) snaps++;
          else stepViolations.push(`${step.toFixed(4)} m in ${dtMs.toFixed(1)} ms over its ${cap.toFixed(4)} m cap at ${Math.round(performance.now() - t0)} ms`);
          return;
        }
        if (cap > 0) maxStepRatio = Math.max(maxStepRatio, step / cap);
        if (step > maxStep) {
          maxStep = step;
          maxStepAt = performance.now() - t0;
          maxStepDtMs = dtMs;
          maxStepCap = cap;
        }
      };
      if (during === "nudge")
        setTimeout(() => {
          const v = interp.visuals.get(id);
          if (v) v.x += 0.5;
        }, ms / 2);
      if (during === "drop") {
        // Only a replay has a socket to drop.
        const t = s.transport;
        if (s.mode !== "replay" || !("disconnect" in t)) throw new Error("drop needs the replay transport");
        t.disconnect(performance.now());
        s.driver.disconnected("socket closed (capture)");
        setTimeout(() => t.reconnect(performance.now(), s.driver.resumeParams(), true), ms / 3);
      }
      try {
        await new Promise<void>((resolve) => {
          const f = () => {
            const ph = s.driver.info.phase;
            if (phases.at(-1) !== ph) phases.push(ph);
            frames++;
            if (performance.now() - t0 < ms) requestAnimationFrame(f);
            else resolve();
          };
          requestAnimationFrame(f);
        });
      } finally {
        delete (interp as { update?: unknown }).update; // back to the prototype's method
      }
      return { frames, maxStep, maxStepAt, maxStepDtMs, maxStepCap, maxStepRatio, snaps, stepViolations, phases, resyncs: s.driver.info.resyncCount, backfills: s.driver.info.backfillCount, decisions: s.driver.decisions.slice(-12).map((d) => JSON.stringify(d)) };
    },
    [ms, during] as const,
  );
}

// --window-position x,y opens the window there (screen points, top-left origin). The display under
// it sets the refresh rate, and so the frame interval and the GPU's clocks: pin it when comparing runs.
const windowPosition = opt("window-position", "");
interface EditTiming {
  pos: { x: number; y: number; z: number };
  /** Dirty chunks the edit queued (the cell's chunk and every chunk its one-cell halo reaches). */
  chunks: number;
  publishMillis: number;
  /** Animation frames from the publication to the one whose render first draws the new mesh; -1 if none did. */
  frames: number;
  millis: number;
  /** Region meshes whose geometry the edit replaced (fine and coarse levels). */
  replaced: string[];
  spans: Record<string, number>;
}
const EDIT_FRAMES = 240;

/**
 * A local scripted edit, timed in the page: one stone block on the ground at four render-region
 * corners (32 m regions, so also chunk corners) near the island's centre, one after another. Each
 * goes through BlockStore.applyChange with its chunk stamp computed by the shared codec, the seam
 * Plan 4's blocks_changed binds, and reaches the scene as an edit publication. The stream never
 * carries block changes in Plan 3, so the scene's publish listener is captured by attaching a
 * stand-in sync (it holds no store, so attaching publishes nothing); the real sync is re-attached
 * afterwards. A frame "draws the new mesh" when the terrain has no chunk left to mesh after the
 * scene's own frame callback: an edit's regions swap together in the call that empties the queue.
 */
async function timeEdits(page: Page): Promise<EditTiming[]> {
  return page.evaluate(
    async ([maxFrames]) => {
      const s = window.symbios!;
      const scene = s.scene;
      const real = s.sync;
      const url = performance.getEntriesByType("resource").map((e) => e.name).find((n) => new URL(n).pathname.endsWith("/packages/contracts/src/index.ts"));
      if (url === undefined) throw new Error("edit timing needs the dev server (the shared codec's module URL)");
      const codec = (await import(/* @vite-ignore */ url)) as typeof import("@symbios/contracts");
      let listener: { publish(pub: unknown): void } | undefined;
      const standIn = {
        get store() {
          return undefined;
        },
        get status() {
          return real.status;
        },
        subscribe(l: { publish(pub: unknown): void }) {
          listener = l;
          return () => {};
        },
      };
      scene.attach(s.driver, standIn as unknown as typeof real);
      const nextFrame = () => new Promise<void>((r) => requestAnimationFrame(() => r()));
      const results: EditTiming[] = [];
      try {
        const v = scene.ground!.store.volume;
        const cx = v.size.x / 2;
        const cz = v.size.z / 2;
        for (const [bx, bz] of [[cx - 1, cz - 1], [cx - 65, cz - 1], [cx - 1, cz - 65], [cx + 63, cz - 1]] as const) {
          const store = scene.ground!.store;
          const bm = v.blockMeters;
          const hit = scene.ground!.exterior(v.origin.x + (bx + 0.5) * bm, v.origin.z + (bz + 0.5) * bm);
          if (hit === undefined) throw new Error(`no ground at block column (${bx}, ${bz})`);
          const pos = { x: bx, y: hit.block.y + 1, z: bz };
          const from = store.materialAt(pos);
          const to = store.materials.indexOf("stone");
          const i = store.chunkIndexAt(pos);
          const c = store.chunk(i);
          const values = c.cells !== undefined ? c.cells.slice() : new Uint16Array(codec.CHUNK_CELLS).fill(c.uniform!);
          values[codec.cellIndex(pos.x & 15, pos.y & 15, pos.z & 15)] = to;
          const seq = store.eventCursor + 1;
          const applied = store.applyChange({ cells: [{ pos, from, to }], wet: [], bodies: [], removedBodies: [], chunks: [{ i, revision: seq, fingerprint: codec.chunkFingerprint(values, c.wet) }], scenery: [] }, seq);
          // The region meshes' geometries before the edit, to count those the edit replaced.
          const geometries = () => {
            const m = new Map<string, number>();
            scene.static.getObjectByName("blocks")?.traverse((o) => {
              const g = (o as { geometry?: { id: number } }).geometry;
              if (g) m.set(o.name, g.id);
            });
            return m;
          };
          const before = geometries();
          const t0 = performance.now();
          listener!.publish({ kind: "edit", store: applied.store, previous: store, changedChunks: applied.changedChunks, changedBodies: applied.changedBodies, changedCells: applied.changedCells, changedScenery: applied.changedScenery });
          const publishMillis = performance.now() - t0;
          const chunks = scene.stats().terrain!.pending;
          let frames = -1;
          for (let f = 1; f <= maxFrames; f++) {
            // Registered after the scene's loop for this frame, so this runs after its render.
            await nextFrame();
            if (scene.stats().terrain!.pending === 0 && scene.ground!.store === applied.store) {
              frames = f;
              break;
            }
          }
          const millis = performance.now() - t0;
          const after = geometries();
          const replaced = [...after].filter(([name, id]) => before.get(name) !== id).map(([name]) => name).sort();
          const spans: Record<string, number> = {};
          for (const e of performance.getEntriesByType("measure")) {
            if (!e.name.startsWith("symbios:") || e.startTime < t0) continue;
            const k = e.name.slice("symbios:".length);
            spans[k] = Math.round(((spans[k] ?? 0) + e.duration) * 10) / 10;
          }
          results.push({ pos, chunks, publishMillis: Math.round(publishMillis * 10) / 10, frames, millis: Math.round(millis * 10) / 10, replaced, spans });
          for (let f = 0; f < 10; f++) await nextFrame();
        }
      } finally {
        scene.attach(s.driver, real);
      }
      return results;
    },
    [EDIT_FRAMES] as const,
  );
}

const browser = await chromium.launch({ channel: "chrome", headless: false, args: ["--hide-scrollbars", "--disable-background-timer-throttling", ...(windowPosition ? [`--window-position=${windowPosition}`] : [])] });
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
let trackerBlind = false;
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
  // The step check itself: a 0.5 m jump between frames must be reported.
  const nudge = await track(page, 3000, "nudge");
  console.log(`tracker self-test (0.5 m nudge): ${nudge.stepViolations.length} violations reported`);
  if (nudge.stepViolations.length === 0) trackerBlind = true;
}

// ---- a block edit at a render-region corner: the frame its mesh is drawn
const editFailures: string[] = [];
if (runChecks || args.includes("--edit")) {
  await visit(`stream=day&seek=118&view=home&rate=0&hud=0&dpr=${DPR}`);
  await ready(page);
  await page.waitForTimeout(2000);
  const edits = await timeEdits(page);
  checks["edit-corner"] = edits;
  for (const e of edits) console.log(`edit at ${JSON.stringify(e.pos)}: ${e.chunks} chunks; drawn in frame ${e.frames} after the publication, ${e.millis} ms (publish ${e.publishMillis} ms); replaced ${e.replaced.join(" ")}; ${JSON.stringify(e.spans)}`);
  for (const e of edits) {
    if (e.frames < 0) editFailures.push(`edit at ${JSON.stringify(e.pos)}: its mesh was not drawn within ${EDIT_FRAMES} frames`);
    // A corner block's halo reaches four regions: each must have swapped its mesh.
    else if (new Set(e.replaced.map((n) => n.replace(/_coarse$/, ""))).size < 4) editFailures.push(`edit at ${JSON.stringify(e.pos)}: only ${e.replaced.join(", ")} were replaced`);
  }
}

const liveFailures: string[] = [];
if (args.includes("--live")) {
  // The live socket passes through a route that can stall it: the connection stays open and the
  // runtime's messages stop, as when the runtime hangs.
  let stalled = false;
  let heartbeatMillis = 0;
  await page.routeWebSocket((url) => url.pathname.startsWith("/v1/"), (ws) => {
    const server = ws.connectToServer();
    ws.onMessage((m) => server.send(m));
    server.onMessage((m) => {
      if (stalled) return;
      const hello = typeof m === "string" && heartbeatMillis === 0 ? /"heartbeatIntervalMillis":(\d+)/.exec(m) : null;
      if (hello) heartbeatMillis = Number(hello[1]);
      ws.send(m);
    });
  });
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

  // The runtime falls silent. The page must leave `live` 2.5 heartbeats (the driver's stale
  // threshold) after its last message, give or take a frame, and the banner, refreshed every
  // 250 ms, must say so. From the stall, that is about 2.5 heartbeats: messages already in flight
  // through the route, a frame and the banner refresh come on top.
  const limits = { afterLastMessage: heartbeatMillis * 2.5 + 50, bannerAfterPhase: 300, afterStall: heartbeatMillis * 2.5 + 750 };
  stalled = true;
  const stale = await page.evaluate(async (wait) => {
    const s = window.symbios!;
    const banner = () => document.querySelector<HTMLElement>("#scene-status")!;
    const t0 = performance.now();
    let left = 0;
    let lastMessage = 0;
    let shown = 0;
    await new Promise<void>((resolve) => {
      const f = (now: number) => {
        if (left === 0 && s.driver.info.phase !== "live") {
          left = now;
          lastMessage = s.driver.info.lastMessageWallMillis;
        }
        if (left > 0 && shown === 0 && !banner().hidden && /stale|disconnected/.test(banner().textContent ?? "")) shown = now;
        if (shown > 0 || now - t0 > wait) resolve();
        else requestAnimationFrame(f);
      };
      requestAnimationFrame(f);
    });
    return {
      phase: s.driver.info.phase,
      leftLiveAfterLastMessageMillis: left > 0 ? Math.round(left - lastMessage) : -1,
      bannerAfterPhaseMillis: shown > 0 ? Math.round(shown - left) : -1,
      bannerAfterStallMillis: shown > 0 ? Math.round(shown - t0) : -1,
      banner: banner().hidden ? "" : (banner().textContent ?? ""),
    };
  }, limits.afterStall + 3000);
  stalled = false;
  const resumed = await page
    .waitForFunction(() => window.symbios!.driver.info.phase === "live", undefined, { timeout: 4 * heartbeatMillis + 5000 })
    .then(() => true, () => false);
  checks["live-stall"] = { heartbeatMillis, limits, ...stale, resumed };
  console.log(`live-stall: ${JSON.stringify(checks["live-stall"])}`);
  if (heartbeatMillis === 0) liveFailures.push("live-stall: no hello seen on the routed socket");
  else if (
    stale.leftLiveAfterLastMessageMillis < 0 || stale.leftLiveAfterLastMessageMillis > limits.afterLastMessage ||
    stale.bannerAfterPhaseMillis < 0 || stale.bannerAfterPhaseMillis > limits.bannerAfterPhase ||
    stale.bannerAfterStallMillis > limits.afterStall
  )
    liveFailures.push(`live-stall: ${JSON.stringify(stale)} over ${JSON.stringify(limits)}`);
  if (!resumed) liveFailures.push("live-stall: did not return to live after the stall");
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

// ---- pose steps: every per-frame step within the interpolator's speed cap
const stepViolations = Object.entries(checks).flatMap(([k, c]) => ((c as Partial<Tracked>).stepViolations ?? []).map((v) => `${k}: ${v}`));
report.stepViolations = stepViolations;
for (const v of stepViolations) console.error(`pose step violation: ${v}`);
if (trackerBlind) console.error("tracker self-test: a 0.5 m nudge was not reported");

report.errors = errors;
report.renderer = await page.evaluate(() => window.symbios!.scene.metrics.snapshot(window.symbios!.scene.renderer).renderer);
writeFileSync(join(out, "report.json"), `${JSON.stringify(report, null, 2)}\n`);
console.log(`wrote ${out}/report.json; ${errors.length} page errors; ${requests.length} requests, ${violations.length} violations`);
await browser.close();
for (const f of [...liveFailures, ...editFailures]) console.error(f);
if (violations.length > 0 || stepViolations.length > 0 || liveFailures.length > 0 || editFailures.length > 0 || trackerBlind) process.exit(1);
