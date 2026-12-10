// 0B review capture: screenshots, measured frame times and in-browser stream
// checks (reconnection, revision gap, epoch change, pose interpolation), all
// replayed with the runtime stopped, plus the live page with --live.
//
//   pnpm --filter @symbios/web dev            # in another terminal (127.0.0.1:5173)
//   pnpm --filter @symbios/web capture [--base http://127.0.0.1:5173] [--out assets/captures/0b-review]
//     [--shots a,b,c]   only the named shots
//     [--no-checks]     skip the stream checks
//     [--window-position x,y]  open the window on a given display (fixes the refresh rate)
//     [--edit]          only time the recorded block edits (build-a-wall) per frame; its report goes to
//                       apps/web/.captures/edit unless --out is given
//     [--breach]        only replay breach-the-lake (plan 5's lake breach) at view=breach and rate 10,
//                       with the shipped falls and with ?falls=dense: frames to draw each flow
//                       publication (budget EDIT_FRAMES), water and falls swaps, the lake before and
//                       after, and breach-before.png, breach-after.png and breach-after-dense.png; its
//                       report goes to apps/web/.captures/breach unless --out is given
//     [--live]          also check the live page (needs `go run ./cmd/runtime` behind the dev proxy),
//                       and that a stalled socket turns the page stale within 2.5 heartbeats
// Every requested URL is logged into the report and checked: no page reads the
// retired heightfield (terrain/), a replay never calls the runtime (/v1/), and
// the live page never reads the recorded block export. A violation fails the run,
// and so does any page error or console error reported during the run.
// So does a stream check's pose step over the interpolator's speed cap (measured
// around the scene's own interp.update, with the frame dt the scene passed it).
// A partial run (--shots or --no-checks) needs its own --out, so it never
// overwrites the full review report; --edit and --breach alone write to untracked scratch by default.
// --out may be relative to the repo or absolute.
//
// Uses the locally installed Google Chrome through playwright-core, headed so
// WebGL runs on the real GPU (headless Chrome may fall back to a software
// rasteriser and the frame times would mean nothing).
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium, type Page } from "playwright-core";
import { captureFailures, type CaptureOutcome } from "./capture-verdict.ts";

const args = process.argv.slice(2);
const opt = (name: string, def: string) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1]! : def;
};
const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const base = opt("base", "http://127.0.0.1:5173");
const editOnly = args.includes("--edit");
const breachOnly = args.includes("--breach");
const out = resolve(repo, opt("out", breachOnly ? "apps/web/.captures/breach" : editOnly ? "apps/web/.captures/edit" : "assets/captures/0b-review"));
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
const runChecks = !args.includes("--no-checks") && !editOnly && !breachOnly;
const selected = wanted ? wanted.split(",").map((n) => SHOTS.find((s) => s.name === n) ?? unknownShot(n)) : editOnly || breachOnly ? [] : SHOTS;
if ((wanted || args.includes("--no-checks")) && !args.includes("--out")) {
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
  /** The edit's event seq, and the cell it wrote. */
  seq: number;
  pos: { x: number; y: number; z: number } | undefined;
  /** The scene drew an accepted baseline when the edit arrived (else the count would time the world's load). */
  ready: boolean;
  /** Chunks the edit queued for meshing (its chunk and every chunk its one-cell halo reaches). */
  chunks: number;
  /** The scene's draw of the publication (`symbios:publish edit`). */
  publishMillis: number;
  /**
   * Animation frames from the one that received the publication to the one whose render first
   * draws the edit, inclusive: 1 is the publication frame's own render. -1 if none did within
   * EDIT_WAIT_FRAMES.
   */
  frames: number;
  millis: number;
  /** Region meshes whose geometry the edit replaced (fine and coarse levels). */
  replaced: string[];
  spans: Record<string, number>;
}
/** The two-frame edit gate (plan 4, V3): every recorded edit is drawn within this many frames. */
const EDIT_FRAMES = 2;
/** Frames an edit is followed before it counts as never drawn. */
const EDIT_WAIT_FRAMES = 240;
/** The recorded stream the edits come from, and how many block edits it holds. */
const EDIT_STREAM = "build-a-wall";
const editCount = readFileSync(new URL(`../../../../../contracts/v1/fixtures/streams/${EDIT_STREAM}.jsonl`, import.meta.url), "utf8")
  .trim()
  .split("\n")
  .filter((l) => (JSON.parse(l) as { event?: { payload?: { type?: string } } }).event?.payload?.type === "blocks_changed").length;

interface EditRun {
  edits: EditTiming[];
  /** The block sync when the last edit was drawn, or at the timeout. */
  sync: unknown;
  error: string | undefined;
  /** The drawn ground's store is the sync's. */
  drawnIsSynced: boolean;
}

/**
 * Times the recorded edits of the replayed stream, through the real decoder, BlockStore.applyChange
 * and the scene's publication path (plan 4, V3). A listener subscribed to the page's BlockSync after
 * the scene sees each `edit` publication right after the scene drew it, inside the frame that pumped
 * the event. It then counts animation frames until the terrain has no chunk left to mesh and the
 * drawn ground is the publication's store: an edit's regions swap together in the call that empties
 * the queue. Its frame callbacks run before the page loop's, so each sees the previous frame's render.
 * Call before the stream reaches its first edit.
 */
async function timeEdits(page: Page): Promise<EditRun> {
  return page.evaluate(
    async ([expected, waitFrames]) => {
      const s = window.symbios!;
      const scene = s.scene;
      // The region meshes' geometries, to count those an edit replaced.
      const geometries = () => {
        const m = new Map<string, number>();
        scene.static.getObjectByName("blocks")?.traverse((o) => {
          const g = (o as { geometry?: { id: number } }).geometry;
          if (g) m.set(o.name, g.id);
        });
        return m;
      };
      const edits: EditTiming[] = [];
      await new Promise<void>((resolve) => {
        let detach = () => {};
        const timer = setTimeout(() => {
          detach();
          resolve();
        }, 60_000);
        detach = s.sync.subscribe({
          publish(pub) {
            if (pub.kind !== "edit") return;
            const measured = performance.getEntriesByType("measure").filter((e) => e.name === "symbios:publish edit").at(-1);
            const t0 = measured?.startTime ?? performance.now();
            const ready = scene.ready;
            const chunks = scene.stats().terrain!.pending;
            const before = geometries();
            let frames = 0;
            const done = (drawn: number) => {
              const now = performance.now();
              const after = geometries();
              const spans: Record<string, number> = {};
              for (const e of performance.getEntriesByType("measure")) {
                if (!e.name.startsWith("symbios:") || e.startTime < t0 || e.startTime > now) continue;
                const k = e.name.slice("symbios:".length);
                spans[k] = Math.round(((spans[k] ?? 0) + e.duration) * 10) / 10;
              }
              edits.push({
                seq: pub.store.eventCursor,
                pos: pub.changedCells?.[0],
                ready,
                chunks,
                publishMillis: Math.round((measured?.duration ?? 0) * 10) / 10,
                frames: drawn,
                millis: Math.round((now - t0) * 10) / 10,
                replaced: [...after].filter(([name, id]) => before.get(name) !== id).map(([name]) => name).sort(),
                spans,
              });
              if (edits.length === expected) {
                clearTimeout(timer);
                detach();
                resolve();
              }
            };
            const frame = () => {
              frames++;
              if (scene.stats().terrain!.pending === 0 && scene.ground?.store === pub.store) done(frames);
              else if (frames >= waitFrames) done(-1);
              else requestAnimationFrame(frame);
            };
            requestAnimationFrame(frame);
          },
        });
      });
      return { edits, sync: s.sync.status, error: scene.error, drawnIsSynced: scene.ground?.store === s.sync.store };
    },
    [editCount, EDIT_WAIT_FRAMES] as const,
  );
}

/** The recorded lake breach (plan 5, G2): the dig, the new fall and two level drops. */
const BREACH_STREAM = "breach-the-lake";
/** The replay's time scale for the breach: its dig comes 6 s of wall time after the snapshot. */
const BREACH_RATE = 10;
const breachEdits = readFileSync(new URL(`../../../../../contracts/v1/fixtures/streams/${BREACH_STREAM}.jsonl`, import.meta.url), "utf8")
  .trim()
  .split("\n")
  .map((l) => (JSON.parse(l) as { event?: { seq: number; payload?: { type?: string; cause?: string } } }).event)
  .filter((e) => e?.payload?.type === "blocks_changed")
  .map((e) => ({ seq: e!.seq, cause: e!.payload!.cause! }));

/** The lake as the drawn ground holds it. */
interface LakeState {
  levelMm: number;
  volumeLiters: number | undefined;
  falls: string[];
}

interface BreachTiming {
  seq: number;
  /** The stream's cause for the event, filled in after the run. */
  cause: string;
  /** Drawn, or given up on after EDIT_WAIT_FRAMES. */
  done: boolean;
  ready: boolean;
  /** As EditTiming: frames from the publication's own to the one whose render first draws it. */
  frames: number;
  millis: number;
  publishMillis: number;
  /** Chunks queued for meshing when the publication was drawn. */
  chunks: number;
  /** The water rig's last apply: regions rebuilt, surfaces moved in place, meshes in the scene. */
  water: { regionsBuilt: number; moved: number; meshes: number };
  /** Water meshes whose geometry the publication replaced, added or removed, by name. */
  waterSwaps: string[];
  /** The falls rig after its apply. */
  falls: { emitters: number; cubes: number; opened: number; closed: number };
  lake: LakeState | undefined;
}

interface BreachRun {
  edits: BreachTiming[];
  sync: unknown;
  error: string | undefined;
  drawnIsSynced: boolean;
}

/**
 * Times every block publication of the replayed breach as timeEdits does, and records what each
 * did to the water and the falls. Call before the stream reaches its first edit.
 */
async function timeBreach(page: Page): Promise<BreachRun> {
  return page.evaluate(
    async ([expected, waitFrames]) => {
      const s = window.symbios!;
      const scene = s.scene;
      const lake = (): LakeState | undefined => {
        const b = scene.ground?.store.waterBody("wb_lake");
        return b && { levelMm: b.levelMm, volumeLiters: b.volumeLiters, falls: b.falls.map((f) => `${f.at.x},${f.at.y},${f.at.z},${f.to}`) };
      };
      const waterMeshes = () => {
        const m = new Map<string, number>();
        scene.water!.group.traverse((o) => {
          const g = (o as { geometry?: { id: number } }).geometry;
          if (g && o !== scene.water!.group) m.set(o.name, g.id);
        });
        return m;
      };
      let lastWater = waterMeshes();
      const edits: BreachTiming[] = [];
      await new Promise<void>((resolve) => {
        let detach = () => {};
        const timer = setTimeout(() => {
          detach();
          resolve();
        }, 90_000);
        detach = s.sync.subscribe({
          publish(pub) {
            if (pub.kind !== "edit") {
              // The baseline: the water the first edit is compared with.
              lastWater = waterMeshes();
              return;
            }
            const measured = performance.getEntriesByType("measure").filter((e) => e.name === "symbios:publish edit").at(-1);
            const t0 = measured?.startTime ?? performance.now();
            const ready = scene.ready;
            const chunks = scene.stats().terrain!.pending;
            const nowWater = waterMeshes();
            const waterSwaps = [...new Set([...lastWater.keys(), ...nowWater.keys()])].filter((k) => lastWater.get(k) !== nowWater.get(k)).sort();
            lastWater = nowWater;
            const w = scene.water!.stats;
            const entry: BreachTiming = {
              seq: pub.store.eventCursor,
              cause: "",
              done: false,
              ready,
              frames: -1,
              millis: -1,
              publishMillis: Math.round((measured?.duration ?? 0) * 10) / 10,
              chunks,
              water: { regionsBuilt: w.regionsBuilt, moved: w.moved, meshes: w.meshes },
              waterSwaps,
              falls: scene.falls!.stats(),
              lake: lake(),
            };
            edits.push(entry);
            let frames = 0;
            const frame = () => {
              frames++;
              if (scene.stats().terrain!.pending === 0 && scene.ground?.store === pub.store) {
                entry.frames = frames;
                entry.millis = Math.round((performance.now() - t0) * 10) / 10;
              } else if (frames < waitFrames) {
                requestAnimationFrame(frame);
                return;
              }
              // Drawn, or given up after waitFrames (frames and millis stay -1).
              entry.done = true;
              if (edits.length === expected && edits.every((e) => e.done)) {
                clearTimeout(timer);
                detach();
                resolve();
              }
            };
            requestAnimationFrame(frame);
          },
        });
      });
      return { edits, sync: s.sync.status, error: scene.error, drawnIsSynced: scene.ground?.store === s.sync.store };
    },
    [breachEdits.length, EDIT_WAIT_FRAMES] as const,
  );
}

const browser = await chromium.launch({ channel: "chrome", headless: false, args: ["--hide-scrollbars", "--disable-background-timer-throttling", ...(windowPosition ? [`--window-position=${windowPosition}`] : [])] });
// What the run found. The verdict waits until the browser has closed.
let outcome: CaptureOutcome;
try {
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

  // ---- the recorded edits (one cobble block per chunk around a render-region corner): frames to draw each
  const editFailures: string[] = [];
  if (runChecks || editOnly) {
    await visit(`stream=${EDIT_STREAM}&view=home&hud=0&dpr=${DPR}`);
    // Listening from the start: the stream's first edit comes 5 s of replay after its snapshot.
    await attached(page);
    const run = await timeEdits(page);
    checks.edits = { stream: EDIT_STREAM, budgetFrames: EDIT_FRAMES, refreshHz: await page.evaluate(() => Math.round(1000 / window.symbios!.scene.metrics.snapshot(window.symbios!.scene.renderer).intervalP50)), ...run };
    for (const e of run.edits) console.log(`edit ${e.seq} at ${JSON.stringify(e.pos)}: ${e.chunks} chunks; drawn by frame ${e.frames} of the publication, ${e.millis} ms (publish ${e.publishMillis} ms); replaced ${e.replaced.join(" ")}; ${JSON.stringify(e.spans)}`);
    console.log(`edits: sync ${JSON.stringify(run.sync)}; drawn store is the sync's: ${run.drawnIsSynced}; error: ${run.error ?? "none"}`);
    if (run.edits.length !== editCount) editFailures.push(`edits: ${run.edits.length} edit publications drawn, the stream records ${editCount}`);
    for (const e of run.edits) {
      const at = `edit ${e.seq} at ${JSON.stringify(e.pos)}`;
      if (!e.ready) editFailures.push(`${at}: arrived before the scene was ready, so its frames time the world's load`);
      if (e.frames < 0 || e.frames > EDIT_FRAMES) editFailures.push(`${at}: drawn ${e.frames < 0 ? `in none of ${EDIT_WAIT_FRAMES}` : `by frame ${e.frames}`}, over the ${EDIT_FRAMES}-frame budget`);
      // A corner block's halo reaches four regions: each must have swapped its mesh.
      else if (new Set(e.replaced.map((n) => n.replace(/_coarse$/, ""))).size < 4) editFailures.push(`${at}: only ${e.replaced.join(", ")} were replaced`);
    }
    if (run.error !== undefined) editFailures.push(`edits: the scene reports ${run.error}`);
    const sync = run.sync as { state?: string; downloads?: number };
    if (sync.state !== "live" || sync.downloads !== 1) editFailures.push(`edits: the sync is ${sync.state} after ${sync.downloads} downloads; want live after one (no reload)`);
    if (!run.drawnIsSynced) editFailures.push("edits: the drawn store is not the sync's");
  }

  // ---- the recorded lake breach (plan 5, G2): frames, water and falls per flow publication, and the look gate's shots
  if (breachOnly) {
    const variants: { name: string; query: string; before?: string; after: string }[] = [
      { name: "default", query: "", before: "breach-before.png", after: "breach-after.png" },
      { name: "dense", query: "&falls=dense", after: "breach-after-dense.png" },
    ];
    const runs: Record<string, unknown> = {};
    for (const v of variants) {
      await visit(`stream=${BREACH_STREAM}&view=breach&hud=0&rate=${BREACH_RATE}&dpr=${DPR}${v.query}`);
      await attached(page);
      const timing = timeBreach(page);
      const readyMillis = await ready(page);
      // The island drawn, the dig not yet arrived: the lake at rest with its eight y27 falls.
      await page.waitForTimeout(800);
      const atBefore = await page.evaluate(() => {
        const s = window.symbios!;
        const b = s.scene.ground?.store.waterBody("wb_lake");
        const lake: LakeState | undefined = b && { levelMm: b.levelMm, volumeLiters: b.volumeLiters, falls: b.falls.map((f) => `${f.at.x},${f.at.y},${f.at.z},${f.to}`) };
        return { blockRevision: s.sync.status.blockRevision, falls: s.scene.falls!.stats(), lake };
      });
      if (v.before) await page.screenshot({ path: join(out, v.before), type: "png" });
      const run = await timing;
      // Let the new fall's cubes fly, well inside the replay's stale threshold after its last heartbeat.
      await page.waitForTimeout(1500);
      const atAfter = await page.evaluate(() => ({ falls: window.symbios!.scene.falls!.stats(), keys: window.symbios!.scene.falls!.keys(), banner: (document.querySelector<HTMLElement>("#scene-status")?.hidden ?? true) ? "" : (document.querySelector("#scene-status")?.textContent ?? "") }));
      await page.screenshot({ path: join(out, v.after), type: "png" });
      const m = await metrics(page);
      for (const [k, e] of run.edits.entries()) e.cause = breachEdits[k]?.cause ?? "?";
      runs[v.name] = { query: v.query, readyMillis, atBefore, ...run, atAfter, metrics: m, shots: [v.before, v.after].filter(Boolean) };
      console.log(`breach (${v.name}): ready in ${readyMillis} ms; before the dig: block revision ${atBefore.blockRevision}, falls ${JSON.stringify(atBefore.falls)}; lake ${atBefore.lake?.levelMm} mm, ${atBefore.lake?.falls.length} falls`);
      for (const e of run.edits)
        console.log(`  ${e.cause} ${e.seq}: drawn by frame ${e.frames}, ${e.millis} ms (publish ${e.publishMillis} ms); ${e.chunks} chunks; water ${JSON.stringify(e.water)} swapped [${e.waterSwaps.join(" ")}]; falls ${JSON.stringify(e.falls)}; lake ${e.lake?.levelMm} mm, ${e.lake?.falls.length} falls`);
      console.log(`  after: falls ${JSON.stringify(atAfter.falls)}; sync ${JSON.stringify(run.sync)}; drawn store is the sync's: ${run.drawnIsSynced}; error: ${run.error ?? "none"}; banner "${atAfter.banner}"; ${JSON.stringify(m)}`);
      const at = (e: BreachTiming) => `breach (${v.name}) ${e.cause} ${e.seq}`;
      if (atBefore.blockRevision !== 0 && v.before) editFailures.push(`breach (${v.name}): the dig had already arrived (block revision ${atBefore.blockRevision}) when ${v.before} was taken`);
      if (run.edits.length !== breachEdits.length) editFailures.push(`breach (${v.name}): ${run.edits.length} edit publications, the stream records ${breachEdits.length}`);
      for (const e of run.edits) {
        if (!e.ready) editFailures.push(`${at(e)}: arrived before the scene was ready`);
        if (e.frames < 0 || e.frames > EDIT_FRAMES) editFailures.push(`${at(e)}: drawn ${e.frames < 0 ? `in none of ${EDIT_WAIT_FRAMES}` : `by frame ${e.frames}`}, over the ${EDIT_FRAMES}-frame budget`);
      }
      if (run.error !== undefined) editFailures.push(`breach (${v.name}): the scene reports ${run.error}`);
      const sync = run.sync as { state?: string; downloads?: number };
      if (sync.state !== "live" || sync.downloads !== 1) editFailures.push(`breach (${v.name}): the sync is ${sync.state} after ${sync.downloads} downloads; want live after one (no reload)`);
      if (!run.drawnIsSynced) editFailures.push(`breach (${v.name}): the drawn store is not the sync's`);
      if (atAfter.banner !== "") editFailures.push(`breach (${v.name}): the banner reads "${atAfter.banner}" in ${v.after}`);
      if (!atAfter.keys.includes("419,26,202,wb_river_03")) editFailures.push(`breach (${v.name}): no emitter for the new fall (419,26,202) -> wb_river_03`);
    }
    checks.breach = { stream: BREACH_STREAM, rate: BREACH_RATE, budgetFrames: EDIT_FRAMES, refreshHz: await page.evaluate(() => Math.round(1000 / window.symbios!.scene.metrics.snapshot(window.symbios!.scene.renderer).intervalP50)), runs };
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
  outcome = { pageErrors: errors, requestViolations: violations, stepViolations, liveFailures, editFailures, trackerBlind };
} finally {
  // Whatever failed or threw, the headed Chrome window must not outlive the run.
  await browser.close();
}
for (const f of [...outcome.liveFailures, ...outcome.editFailures]) console.error(f);
for (const e of outcome.pageErrors) console.error(`page error: ${e}`);
const failures = captureFailures(outcome);
for (const f of failures) console.error(`capture failed: ${f}`);
if (failures.length > 0) process.exit(1);
