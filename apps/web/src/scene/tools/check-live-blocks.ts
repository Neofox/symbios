// Live block mirror check. Starts its own runtime on a private loopback port, running
// scripts/examples/dig-and-build.json at time scale 4, and a Vite dev server whose /v1 proxy
// (WebSocket included) points at it, then opens the live page in two independent browser contexts.
// Each viewer's epoch and block world fingerprint, recomputed in the page from every cell it holds,
// must equal the runtime's snapshot. Both viewers must load their baseline before the script's first
// blocks_changed, then apply every edit live: after the script and one heartbeat each matches the
// snapshot again, hides exactly the scenery /blocks lists as cleared, and published no reload after
// its baseline. Then the runtime is restarted on the same port: both viewers must leave `live`,
// download the new epoch's blocks and converge on it, again matching the new snapshot. With
// --store-dir the runtime keeps its world in a file store there (SYMBIOS_STORE=file; W1), so the
// restart restores it: the new snapshot and both viewers must also match the block fingerprint from
// before the stop. Without it the runtime runs on SYMBIOS_STORE=memory and restarts cold. Everything
// the check starts is stopped before it exits.
//
// With --until-rest (plan 5, Task 12) it runs --script instead and, once every command completed,
// waits (at most 600 s) until no flow event has arrived for 5 s. Both viewers then match the
// snapshot's epoch, block fingerprint (so every body) and revision, their falls rig draws an emitter
// for every fall /blocks lists and no other, and neither published a reload after its baseline.
// Viewer A, at the `breach` bookmark, saves breach-drained.png when a flow event first shows wb_lake
// at 5500 mm or less, and breach-rest.png at rest; the emitter counts before the lake's dig, when
// the lake's exported falls have all closed, and at rest are reported. No restart follows, unless
// --restart-mid-drain (W1, Task 9): then the runtime is stopped and restarted on its file store at
// that wb_lake moment, both viewers must leave `live` and converge on the new epoch, and the run goes
// on to rest. At rest each viewer must then match the snapshot in the new epoch, hold one baseline
// per epoch and publish no reload after its new baseline. Its store is --store-dir, or a fresh
// temporary directory.
// At each of those moments, and when a flow event first shows wb_lake above 5500 mm again after the
// drain (its refill into y27, where it has barely spread), every viewer's drawn liquid is checked too
// (final review, web Minor 2):
// its Ground's labels must equal a fresh Ground.fromStore of its store, and its water rig must draw,
// per body, exactly the surface its store's cells and labels imply (`impliedSurfaces`); at rest that
// implied surface must also equal the one computed here from /blocks.
//
//   pnpm --dir apps/web exec node src/scene/tools/check-live-blocks.ts
//     [--runtime <binary>]   use a built runtime instead of `go build ./cmd/runtime`
//     [--script scripts/examples/breach.json]   the runtime's command file (default dig-and-build)
//     [--until-rest]         run the script to rest and check the falls, as above
//     [--store-dir <dir>]    keep the world in a file store in <dir> (relative to the repo root, like
//                            --out; e.g. .data/check-live), which must be new or empty
//     [--restart-mid-drain]  with --until-rest: restart the runtime when wb_lake first drains to 5500 mm
//     [--out apps/web/.captures/live-blocks]   report.json and one screenshot per viewer
//                            (apps/web/.captures/breach-live with --until-rest)
//     [--window-position x,y]
//
// Headed Chrome through playwright-core, like the capture tool. Exits non-zero on any failed
// comparison and on any page error or console error other than the refused WebSocket connections
// while the runtime is down.
import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer as createNetServer } from "node:net";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parse } from "@symbios/contracts";
import { chromium, type Browser, type Page } from "playwright-core";
import { createServer, type ViteDevServer } from "vite";
import { ObserverClient } from "../../observer.ts";
import { Ground } from "../blocks/ground.ts";
import { BlockStore } from "../blocks/store.ts";

const args = process.argv.slice(2);
const opt = (name: string, def: string) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1]! : def;
};
const repo = fileURLToPath(new URL("../../../../../", import.meta.url));
const web = join(repo, "apps/web");
const untilRest = args.includes("--until-rest");
const restartMidDrain = args.includes("--restart-mid-drain");
if (restartMidDrain && !untilRest) {
  console.error("--restart-mid-drain needs --until-rest");
  process.exit(2);
}
/** The runtime's file store (W1), or "" for SYMBIOS_STORE=memory. Relative to the repo root. */
let storeDir = opt("store-dir", "") === "" ? "" : resolve(repo, opt("store-dir", ""));
if (storeDir !== "" && existsSync(storeDir) && readdirSync(storeDir).length > 0) {
  console.error(`--store-dir ${storeDir} is not empty: the check needs a fresh store`);
  process.exit(2);
}
const out = resolve(repo, opt("out", untilRest ? "apps/web/.captures/breach-live" : "apps/web/.captures/live-blocks"));
const windowPosition = opt("window-position", "");
const WORLD = "wld_island";
const READY_MILLIS = 90_000;
const CONVERGE_MILLIS = 60_000;
/** The runtime's command file and its time scale: the script ends about 41 s after start at 4x. */
const SCRIPT = opt("script", "scripts/examples/dig-and-build.json");
const TIME_SCALE = "4";
const SCRIPT_MILLIS = 180_000;
/** --until-rest: the island is at rest once no flow event has arrived for this long, within REST_MILLIS. */
const QUIET_MILLIS = 5_000;
const REST_MILLIS = 600_000;
/** The lake level at which breach-drained.png is taken (plan 5, G2: y27 drains below it). */
const DRAINED_MM = 5500;
/** Longer than the stream's 2 s heartbeat interval. */
const HEARTBEAT_WAIT_MILLIS = 2_500;

interface Snapshot {
  epoch: string;
  eventCursor: number;
  blocks: { revision: number; fingerprint: string };
}

interface ViewerState {
  ready: boolean;
  phase: string;
  driverEpoch: string | undefined;
  syncEpoch: string | undefined;
  syncState: string;
  blockRevision: number | undefined;
  downloads: number;
  storeEpoch: string | undefined;
  /** The fingerprint the store verified at download (the download's, after recomputing it). */
  storeFingerprint: string | undefined;
  /** The world fingerprint recomputed here from every chunk's cells, wet bits and the bodies. */
  recomputedFingerprint: string | undefined;
  chunks: number;
  recomputeMillis: number;
  sameStore: boolean;
}

const failures: string[] = [];
const fail = (msg: string) => {
  failures.push(msg);
  console.error(`FAIL ${msg}`);
};

function freePort(): Promise<number> {
  return new Promise((ok, no) => {
    const s = createNetServer();
    s.unref();
    s.on("error", no);
    s.listen(0, "127.0.0.1", () => {
      const port = (s.address() as { port: number }).port;
      s.close(() => ok(port));
    });
  });
}

const delay = (ms: number) => new Promise((r) => setTimeout(r, ms));

/** Polls `get` until it returns a value or `ms` passes. */
async function until<T>(what: string, ms: number, get: () => Promise<T | undefined>): Promise<T> {
  const t0 = Date.now();
  for (;;) {
    const v = await get().catch(() => undefined);
    if (v !== undefined) return v;
    if (Date.now() - t0 > ms) throw new Error(`timed out after ${ms} ms waiting for ${what}`);
    await delay(200);
  }
}

/** All intervening edits must be covered, with no publication inside a plant batch.
 * From a plant edit up to the next summary the mirror publishes one joined change. */
function checkPublications(label: string, pubs: Publication[], edits: { seq: number; plant: boolean; prefix: boolean }[]): void {
  let i = 0;
  for (const pub of pubs) {
    const first = edits[i];
    if (first?.plant) while (edits[i] && edits[i]!.seq < pub.eventCursor) i++;
    if (edits[i]?.seq !== pub.eventCursor || edits[i]!.prefix) {
      fail(`${label}: unexpected or partial publication at ${pub.eventCursor}`);
      return;
    }
    i++;
  }
  if (i !== edits.length) fail(`${label}: only ${i} of ${edits.length} edits covered`);
}

type ScriptEvent = Awaited<ReturnType<ObserverClient["backfill"]>>[number];

/**
 * A command script followed through the runtime's event log: every new event since the last
 * poll goes to `onEvent`, and the script's completed commands and the first one to stop (failed,
 * rejected or cancelled) are kept. Shared by the run to rest and the run to the script's end.
 */
class ScriptWatch {
  readonly script: { commandId: string }[];
  readonly completed = new Set<string>();
  lastSeq = 0;
  stopped: string | undefined;
  readonly #observer: ObserverClient;

  constructor(runtimePort: number) {
    this.script = (JSON.parse(readFileSync(join(repo, SCRIPT), "utf8")) as unknown[]).map((c) => parse("ActionCommand", c));
    this.#observer = new ObserverClient(`http://127.0.0.1:${runtimePort}`);
  }

  /** Reads the events after the last one read. */
  async poll(onEvent: (e: ScriptEvent) => void): Promise<void> {
    for (const e of await this.#observer.backfill(WORLD, this.lastSeq)) {
      this.lastSeq = e.seq;
      onEvent(e);
      const p = e.payload;
      if (p.type !== "action_status_changed") continue;
      if (p.status === "completed") this.completed.add(p.commandId);
      else if (p.status === "failed" || p.status === "rejected" || p.status === "cancelled") this.stopped ??= `${p.commandId} (${p.kind}) ${p.status}: ${p.reasonCode}`;
    }
  }

  get done(): boolean {
    return this.script.every((c) => this.completed.has(c.commandId));
  }
}

function buildRuntime(dir: string): string {
  const bin = join(dir, "runtime");
  const go = spawnSync("go", ["build", "-o", bin, "./cmd/runtime"], { cwd: repo, stdio: "inherit" });
  if (go.error || go.status !== 0) {
    // `go` may live behind mise only.
    const viaMise = spawnSync("mise", ["exec", "--", "go", "build", "-o", bin, "./cmd/runtime"], { cwd: repo, stdio: "inherit" });
    if (viaMise.error || viaMise.status !== 0) throw new Error("could not build ./cmd/runtime (go build failed)");
  }
  return bin;
}

let runtime: ChildProcess | undefined;
const runtimeLog: string[] = [];

/** Starts the runtime binary from the repo root, isolated from any operator configuration. */
async function startRuntime(bin: string, port: number): Promise<void> {
  const env = {
    ...process.env,
    SYMBIOS_ADDR: `127.0.0.1:${port}`,
    SYMBIOS_WORLD_DIR: "worlds/island",
    SYMBIOS_ASSET_DIR: "assets/runtime",
    SYMBIOS_COMMAND_FILE: SCRIPT,
    SYMBIOS_DATABASE_URL: "",
    // Never the operator's world store (pre-flight M17): memory, or the check's own file store.
    SYMBIOS_STORE: storeDir === "" ? "memory" : "file",
    SYMBIOS_STORE_DIR: storeDir,
    SYMBIOS_ADMIN_TOKEN: "",
    SYMBIOS_PRICING_FILE: "",
    SYMBIOS_TIME_SCALE: TIME_SCALE,
  };
  const child = spawn(bin, [], { cwd: repo, env, stdio: ["ignore", "pipe", "pipe"] });
  runtime = child;
  const keep = (b: Buffer) => runtimeLog.push(...b.toString().split("\n").filter(Boolean));
  child.stdout!.on("data", keep);
  child.stderr!.on("data", keep);
  await until(`the runtime on :${port}`, 30_000, async () => {
    if (child.exitCode !== null) throw new Error(`runtime exited with ${child.exitCode}: ${runtimeLog.slice(-5).join(" | ")}`);
    const r = await fetch(`http://127.0.0.1:${port}/readyz`);
    return r.ok ? true : undefined;
  });
}

async function stopRuntime(): Promise<void> {
  const child = runtime;
  runtime = undefined;
  if (!child || child.exitCode !== null || child.signalCode !== null) return;
  const exited = new Promise<void>((r) => child.once("exit", () => r()));
  child.kill("SIGTERM");
  const killed = await Promise.race([exited.then(() => true), delay(5000).then(() => false)]);
  if (!killed) {
    child.kill("SIGKILL");
    await exited;
  }
}

async function snapshot(port: number): Promise<Snapshot> {
  const r = await fetch(`http://127.0.0.1:${port}/v1/worlds/${WORLD}/snapshot`);
  if (!r.ok) throw new Error(`snapshot: HTTP ${r.status}`);
  const s = (await r.json()) as Snapshot;
  return { epoch: s.epoch, eventCursor: s.eventCursor, blocks: { revision: s.blocks.revision, fingerprint: s.blocks.fingerprint } };
}

/**
 * Reads a viewer's state. The world fingerprint is recomputed with the shared codec (the module the
 * page itself imports, through the dev server) from the cells of the store the scene draws.
 */
async function viewerState(page: Page, contracts: string): Promise<ViewerState> {
  return page.evaluate(async (contracts) => {
    const s = window.symbios!;
    const { chunkFingerprint, worldFingerprint, CHUNK_CELLS } = (await import(/* @vite-ignore */ contracts)) as typeof import("@symbios/contracts");
    const store = s.scene.ground?.store;
    let recomputedFingerprint: string | undefined;
    let recomputeMillis = 0;
    if (store) {
      const t0 = performance.now();
      const fingerprints: string[] = [];
      for (let i = 0; i < store.chunkCount; i++) {
        const c = store.chunk(i);
        fingerprints.push(chunkFingerprint(c.cells ?? new Uint16Array(CHUNK_CELLS).fill(c.uniform!), c.wet));
      }
      recomputedFingerprint = worldFingerprint(fingerprints, store.water, store.props, store.plants);
      recomputeMillis = Math.round(performance.now() - t0);
    }
    const st = s.sync.status;
    return {
      ready: s.ready,
      phase: s.driver.info.phase,
      driverEpoch: s.driver.info.epoch,
      syncEpoch: st.epoch,
      syncState: st.state,
      blockRevision: st.blockRevision,
      downloads: st.downloads,
      storeEpoch: store?.epoch,
      storeFingerprint: store?.fingerprint,
      recomputedFingerprint,
      chunks: store?.chunkCount ?? 0,
      recomputeMillis,
      sameStore: store !== undefined && store === s.sync.store,
    };
  }, contracts);
}

function compare(label: string, v: ViewerState, snap: Snapshot): void {
  if (!v.ready) fail(`${label}: not ready (phase ${v.phase}, sync ${v.syncState})`);
  if (v.phase !== "live") fail(`${label}: phase ${v.phase}, not live`);
  for (const [k, e] of [["driver", v.driverEpoch], ["sync", v.syncEpoch], ["drawn store", v.storeEpoch]] as const) {
    if (e !== snap.epoch) fail(`${label}: ${k} epoch ${e} is not the snapshot's ${snap.epoch}`);
  }
  if (!v.sameStore) fail(`${label}: the scene draws a store other than the sync's published one`);
  if (v.recomputedFingerprint !== snap.blocks.fingerprint) fail(`${label}: recomputed fingerprint ${v.recomputedFingerprint} is not the snapshot's ${snap.blocks.fingerprint}`);
  if (v.storeFingerprint !== snap.blocks.fingerprint) fail(`${label}: store fingerprint ${v.storeFingerprint} is not the snapshot's ${snap.blocks.fingerprint}`);
  if (v.blockRevision !== snap.blocks.revision) fail(`${label}: block revision ${v.blockRevision} is not the snapshot's ${snap.blocks.revision}`);
}

/** One block publication a viewer's sync made, recorded by the init script below. */
interface Publication {
  kind: "baseline" | "edit" | "reload";
  eventCursor: number;
  epoch: string | undefined;
  changedScenery: number;
}

/**
 * Subscribes to the page's BlockSync the moment the page assigns `window.symbios`, in the same task
 * that starts its socket, so no publication (the baseline included) is missed.
 */
function recordPublications(): void {
  const log: Publication[] = [];
  (window as unknown as { __publications: Publication[] }).__publications = log;
  let value: Window["symbios"];
  Object.defineProperty(window, "symbios", {
    configurable: true,
    get: () => value,
    set: (v: Window["symbios"]) => {
      value = v;
      v?.sync.subscribe({
        publish: (pub) => log.push({ kind: pub.kind, eventCursor: pub.store.eventCursor, epoch: pub.store.epoch, changedScenery: pub.changedScenery.length }),
      });
    },
  });
}

const publications = (page: Page) => page.evaluate(() => (window as unknown as { __publications: Publication[] }).__publications);

/** The scenery a viewer holds cleared (sync store and drawn store) and how many props it hides. */
function sceneryState(page: Page) {
  return page.evaluate(() => {
    const s = window.symbios!;
    return {
      synced: s.sync.store?.clearedScenery() ?? [],
      drawn: s.scene.ground?.store.clearedScenery() ?? [],
      hidden: s.scene.props?.stats().hidden,
      status: s.sync.status,
    };
  });
}

/** The IDs /blocks lists as cleared, ascending. */
async function clearedInBlocks(port: number): Promise<string[]> {
  const w = parse("BlockWorld", await (await fetch(`http://127.0.0.1:${port}/v1/worlds/${WORLD}/blocks`)).json());
  return w.props.filter((p) => p.cleared === true).map((p) => p.id).sort();
}

function compareScenery(label: string, v: Awaited<ReturnType<typeof sceneryState>>, cleared: string[]): void {
  const want = cleared.join(",");
  if (v.synced.join(",") !== want) fail(`${label}: sync store cleared [${v.synced.join(",")}], /blocks [${want}]`);
  if (v.drawn.join(",") !== want) fail(`${label}: drawn store cleared [${v.drawn.join(",")}], /blocks [${want}]`);
  if (v.hidden !== cleared.length) fail(`${label}: PropField hides ${v.hidden} props, /blocks clears ${cleared.length}`);
}

/** The falls /blocks lists, as `x,y,z,to`, ascending. */
async function fallsInBlocks(port: number): Promise<string[]> {
  const w = parse("BlockWorld", await (await fetch(`http://127.0.0.1:${port}/v1/worlds/${WORLD}/blocks`)).json());
  return w.water.flatMap((b) => b.falls.map((f) => `${f.at.x},${f.at.y},${f.at.z},${f.to}`)).sort();
}

/** A viewer's falls rig: its counts and its emitters' keys, ascending. */
function fallsState(page: Page) {
  return page.evaluate(() => {
    const f = window.symbios!.scene.falls!;
    return { ...f.stats(), keys: f.keys().sort(), eventCursor: window.symbios!.sync.status.eventCursor ?? 0 };
  });
}

/** Per body: how many columns its surface covers, and an order-free hash of each column and height. */
type SurfaceDigest = Record<string, { columns: number; hash: number }>;

/**
 * The water surface a Ground's cells and labels imply, per body: the top cell of each of its
 * columns (the cell above is not the body's) at min(level, the cell's top) in mm, unless a solid
 * directly above covers a surface at the cell's top. Self-contained: the page runs it from its
 * source, so both sides compute one rule. `x,z` keys map to millimetres.
 */
function impliedSurfaces(g: Ground): Map<string, Map<string, number>> {
  const store = g.store;
  const grid = store.chunkGrid;
  const v = store.volume;
  const baseMm = Math.round(v.origin.y * 1000), blockMm = Math.round(v.blockMeters * 1000);
  const out = new Map<string, Map<string, number>>();
  for (let c = 0; c < store.chunkCount; c++) {
    const labels = g.waterLabels(c);
    if (labels === undefined) continue;
    const cx = (c % grid.x) * 16, cz = (Math.floor(c / grid.x) % grid.z) * 16, cy = Math.floor(c / (grid.x * grid.z)) * 16;
    for (let i = 0; i < 4096; i++) {
      const ord = labels[i]!;
      if (ord === 0) continue;
      const body = g.labelBody(ord);
      if (body === undefined) continue;
      const x = cx + (i & 15), z = cz + ((i >> 4) & 15), y = cy + (i >> 8);
      if (g.waterAtCell({ x, y: y + 1, z })?.id === body.id) continue;
      const top = baseMm + (y + 1) * blockMm;
      const h = Math.min(body.levelMm, top);
      if (h >= top && g.solidAt({ x, y: y + 1, z })) continue;
      let m = out.get(body.id);
      if (m === undefined) out.set(body.id, (m = new Map()));
      m.set(`${x},${z}`, h);
    }
  }
  return out;
}

/** The digest of surfaces per body, `x,z` keys to millimetres (see SurfaceDigest). */
function digestOf(surfaces: Map<string, Map<string, number>>): SurfaceDigest {
  const out: SurfaceDigest = {};
  for (const [id, cols] of [...surfaces].sort((a, b) => (a[0] < b[0] ? -1 : 1))) {
    let hash = 0;
    for (const [k, h] of cols) {
      const [x, z] = k.split(",").map(Number) as [number, number];
      hash = (hash + ((Math.imul(x, 73856093) ^ Math.imul(z, 19349663) ^ Math.imul(h, 83492791)) >>> 0)) >>> 0;
    }
    out[id] = { columns: cols.size, hash };
  }
  return out;
}

/** What a viewer draws against its store: label and surface mismatches, and its implied digest. */
interface DrawState {
  eventCursor: number;
  labelledCells: number;
  labelMismatches: number;
  labelExamples: string[];
  drawnColumns: number;
  impliedColumns: number;
  missing: number;
  extra: number;
  wrongHeight: number;
  surfaceExamples: string[];
  implied: SurfaceDigest;
}

/**
 * A viewer's drawn liquid, once the scene draws the sync's store: its Ground's labels against
 * Ground.fromStore of the same store (a fresh flood, or the download's verified labels), and its
 * water rig's surfaces, read from the meshes, against `impliedSurfaces` of that fresh Ground.
 */
async function drawState(page: Page): Promise<DrawState> {
  await page.waitForFunction(() => window.symbios!.scene.ground?.store === window.symbios!.sync.store, undefined, { timeout: 30_000, polling: 50 });
  return page.evaluate(
    ({ implied: impliedSrc, digest: digestSrc }) => {
      type G = NonNullable<NonNullable<Window["symbios"]>["scene"]["ground"]>;
      const impliedOf = (0, eval)(`(${impliedSrc})`) as (g: G) => Map<string, Map<string, number>>;
      const digestFn = (0, eval)(`(${digestSrc})`) as (m: Map<string, Map<string, number>>) => Record<string, { columns: number; hash: number }>;
      const s = window.symbios!;
      const g = s.scene.ground!;
      const store = g.store;
      const fresh = g.update({ kind: "baseline", store, previous: undefined, changedChunks: [], changedBodies: [], changedCells: undefined, cellBodies: undefined, changedScenery: [] });
      let labelledCells = 0, labelMismatches = 0;
      const labelExamples: string[] = [];
      for (let c = 0; c < store.chunkCount; c++) {
        const a = g.waterLabels(c), b = fresh.waterLabels(c);
        if (a === undefined && b === undefined) continue;
        for (let i = 0; i < 4096; i++) {
          const ia = a?.[i] ? g.labelBody(a[i]!)?.id : undefined, ib = b?.[i] ? fresh.labelBody(b[i]!)?.id : undefined;
          if (ib !== undefined) labelledCells++;
          if (ia === ib) continue;
          labelMismatches++;
          if (labelExamples.length < 5) labelExamples.push(`chunk ${c} cell ${i}: drawn ${ia}, fresh ${ib}`);
        }
      }
      const implied = impliedOf(fresh);
      const v = store.volume;
      const drawn = new Map<string, Map<string, number>>();
      for (const o of s.scene.water!.group.children) {
        const m = /^water_region_\d+_(.+?)(_capped)?$/.exec(o.name);
        if (m === null) continue;
        const mesh = o as unknown as { geometry: { getAttribute(n: string): { array: ArrayLike<number> } }; position: { y: number } };
        const p = mesh.geometry.getAttribute("position").array;
        let cols = drawn.get(m[1]!);
        if (cols === undefined) drawn.set(m[1]!, (cols = new Map()));
        // MeshBuilder.top: four corners per quad, (x0, z0), (x0, z1), (x1, z1), (x1, z0).
        for (let q = 0; q < p.length; q += 12) {
          const h = Math.round((p[q + 1]! + mesh.position.y) * 1000);
          const bx0 = Math.round((p[q]! - v.origin.x) / v.blockMeters), bx1 = Math.round((p[q + 6]! - v.origin.x) / v.blockMeters);
          const bz0 = Math.round((p[q + 2]! - v.origin.z) / v.blockMeters), bz1 = Math.round((p[q + 8]! - v.origin.z) / v.blockMeters);
          for (let x = bx0; x < bx1; x++) for (let z = bz0; z < bz1; z++) cols.set(`${x},${z}`, h);
        }
      }
      let missing = 0, extra = 0, wrongHeight = 0, drawnColumns = 0, impliedColumns = 0;
      const surfaceExamples: string[] = [];
      const note = (t: string) => {
        if (surfaceExamples.length < 8) surfaceExamples.push(t);
      };
      for (const [id, want] of implied) {
        impliedColumns += want.size;
        const got = drawn.get(id) ?? new Map<string, number>();
        for (const [k, h] of want) {
          const d = got.get(k);
          if (d === undefined) {
            missing++;
            note(`${id} ${k}: not drawn, implied at ${h} mm`);
          } else if (Math.abs(d - h) > 1) {
            wrongHeight++;
            note(`${id} ${k}: drawn at ${d} mm, implied at ${h} mm`);
          }
        }
      }
      for (const [id, got] of drawn) {
        drawnColumns += got.size;
        const want = implied.get(id);
        for (const k of got.keys()) {
          if (want?.has(k)) continue;
          extra++;
          note(`${id} ${k}: drawn, not implied`);
        }
      }
      return {
        eventCursor: s.sync.status.eventCursor ?? 0,
        labelledCells, labelMismatches, labelExamples, drawnColumns, impliedColumns, missing, extra, wrongHeight, surfaceExamples,
        implied: digestFn(implied),
      };
    },
    { implied: impliedSurfaces.toString(), digest: digestOf.toString() },
  );
}

/** Fails on any label or surface mismatch in `d`. */
function compareDrawn(label: string, d: DrawState): void {
  if (d.labelMismatches > 0) fail(`${label}: ${d.labelMismatches} of ${d.labelledCells} water labels differ from Ground.fromStore: ${d.labelExamples.join("; ")}`);
  if (d.missing + d.extra + d.wrongHeight > 0) {
    fail(`${label}: the water rig draws ${d.drawnColumns} columns, the store implies ${d.impliedColumns}: ${d.missing} missing, ${d.extra} extra, ${d.wrongHeight} at the wrong height: ${d.surfaceExamples.join("; ")}`);
  }
}

/** The surface /blocks implies, by the same rule, labelled here from a full download. */
async function surfacesInBlocks(port: number): Promise<SurfaceDigest> {
  const world = parse("BlockWorld", await (await fetch(`http://127.0.0.1:${port}/v1/worlds/${WORLD}/blocks`)).json());
  const rules = parse("WorldManifest", JSON.parse(readFileSync(join(repo, "worlds/island/manifest.json"), "utf8"))).blocks;
  return digestOf(impliedSurfaces(Ground.fromStore(BlockStore.fromFull(world, rules), rules)));
}

/** The drawn state of every viewer at a sample moment, checked and kept for the report. */
async function sampleDrawn(moment: string, viewers: readonly { label: string; page: Page }[], at: number): Promise<Record<string, Omit<DrawState, "implied">>> {
  const out: Record<string, Omit<DrawState, "implied">> = {};
  for (const v of viewers) {
    await reached(v.page, at);
    const full = await drawState(v.page);
    compareDrawn(`${v.label} (${moment}, read at event ${full.eventCursor})`, full);
    const { implied: _implied, ...d } = full;
    out[v.label] = d;
    console.log(`${v.label} (${moment}): read at event ${d.eventCursor}; ${d.labelMismatches} of ${d.labelledCells} labels differ; draws ${d.drawnColumns} columns, implies ${d.impliedColumns} (${d.missing} missing, ${d.extra} extra, ${d.wrongHeight} wrong height)`);
  }
  return out;
}

/** Waits until the viewer's sync has applied event `seq`. */
function reached(page: Page, seq: number): Promise<unknown> {
  return page.waitForFunction((seq) => (window.symbios!.sync.status.eventCursor ?? 0) >= seq, seq, { timeout: 30_000, polling: 50 });
}

/** What a restart observed: the viewers while the runtime was down, the new snapshot, each viewer's convergence. */
interface Restart {
  whileDown: Record<string, string>;
  restartedMillis: number;
  snapshot: Snapshot;
  converged: { ok: boolean; millis: number }[];
  /** The runtime's `runtime: restored` log line, when it restored a store. */
  restoredLog: string | undefined;
}

/**
 * Stops the runtime (SIGTERM, which writes nothing more: a clean stop and a crash take the same
 * path, W1 D4) and starts it again on the same port and store. Both viewers must leave `live` while
 * it is down and converge on the new epoch, which must differ from `previousEpoch`. The console
 * errors of the outage are expected until the viewers have converged.
 */
async function restart(bin: string, port: number, viewers: readonly { label: string; page: Page }[], previousEpoch: string): Promise<Restart> {
  outage = true;
  const stoppedAt = Date.now();
  await stopRuntime();
  const whileDown: Record<string, string> = {};
  for (const v of viewers) {
    whileDown[v.label] = await until(`${v.label} to leave live`, 15_000, async () => {
      const ph = await v.page.evaluate(() => window.symbios!.driver.info.phase);
      return ph !== "live" ? ph : undefined;
    }).catch((e: unknown) => {
      fail(`${v.label}: ${String(e)}`);
      return "live";
    });
  }
  console.log(`runtime stopped; viewers: ${JSON.stringify(whileDown)}`);
  const logged = runtimeLog.length;
  await startRuntime(bin, port);
  const restartedAt = Date.now();
  const snap = await snapshot(port);
  const restoredLog = runtimeLog.slice(logged).find((l) => l.includes("runtime: restored"));
  console.log(`runtime restarted after ${restartedAt - stoppedAt} ms, epoch ${snap.epoch}, blocks ${JSON.stringify(snap.blocks)}${restoredLog ? `; ${restoredLog}` : ""}`);
  if (snap.epoch === previousEpoch) fail(`the restarted runtime kept epoch ${previousEpoch}`);
  if (storeDir !== "" && restoredLog === undefined) fail("the restarted runtime did not log `runtime: restored`: it did not restore its store");
  // Both viewers wait at once, so each one's time is its own.
  const converged = await Promise.all(
    viewers.map(async (v) => {
      const ok = await v.page
        .waitForFunction(
          (epoch) => {
            const s = window.symbios!;
            return s.ready && s.driver.info.phase === "live" && s.driver.info.epoch === epoch && s.sync.status.epoch === epoch && s.scene.ground?.store.epoch === epoch;
          },
          snap.epoch,
          { timeout: CONVERGE_MILLIS, polling: 100 },
        )
        .then(() => true, () => false);
      return { ok, millis: Date.now() - restartedAt };
    }),
  );
  // Refused reconnects that began before the restart may still be reported; the outage ends here.
  outage = false;
  for (const [k, v] of viewers.entries()) {
    if (!converged[k]!.ok) fail(`${v.label}: did not converge on epoch ${snap.epoch} within ${CONVERGE_MILLIS} ms`);
  }
  return { whileDown, restartedMillis: restartedAt - stoppedAt, snapshot: snap, converged, restoredLog };
}

mkdirSync(out, { recursive: true });
const work = mkdtempSync(join(tmpdir(), "symbios-live-blocks-"));
let vite: ViteDevServer | undefined;
let browser: Browser | undefined;
const report: Record<string, unknown> = { startedAt: new Date().toISOString() };
/** Console errors while the runtime is down that are expected: the socket's refused reconnects. */
const OUTAGE_ERRORS = [/WebSocket connection to 'ws:\/\/127\.0\.0\.1:\d+\/v1\/worlds\/wld_island\/stream.*' failed/];
let outage = false;
const pageErrors: { viewer: string; during: "outage" | "running"; text: string; expected: boolean }[] = [];
try {
  const runtimePort = await freePort();
  const vitePort = await freePort();
  report.ports = { runtime: runtimePort, vite: vitePort };
  // --restart-mid-drain must restore, so it keeps a store even without --store-dir.
  if (restartMidDrain && storeDir === "") storeDir = join(work, "store");
  report.store = storeDir === "" ? { kind: "memory" } : { kind: "file", dir: storeDir };
  const bin = opt("runtime", "") || buildRuntime(work);
  await startRuntime(bin, runtimePort);
  const first = await snapshot(runtimePort);
  report.firstSnapshot = first;
  console.log(`runtime on :${runtimePort}, epoch ${first.epoch}, blocks ${JSON.stringify(first.blocks)}`);

  // The dev server reads its proxy target when it loads vite.config.ts.
  process.env.SYMBIOS_RUNTIME_URL = `http://127.0.0.1:${runtimePort}`;
  vite = await createServer({ root: web, configFile: join(web, "vite.config.ts"), logLevel: "warn", server: { host: "127.0.0.1", port: vitePort, strictPort: true } });
  await vite.listen();
  const origin = `http://127.0.0.1:${vitePort}`;
  const contracts = `/@fs${join(repo, "packages/contracts/src/index.ts")}`;
  console.log(`dev server on ${origin}, /v1 -> :${runtimePort}`);

  browser = await chromium.launch({
    channel: "chrome",
    headless: false,
    args: ["--hide-scrollbars", "--disable-background-timer-throttling", "--disable-renderer-backgrounding", "--disable-backgrounding-occluded-windows", ...(windowPosition ? [`--window-position=${windowPosition}`] : [])],
  });
  const viewers: { label: string; page: Page }[] = [];
  for (const label of ["viewer A", "viewer B"]) {
    // Separate contexts: no shared cache, storage or connection.
    const ctx = await browser.newContext({ viewport: { width: 1280, height: 720 }, deviceScaleFactor: 1 });
    await ctx.addInitScript(recordPublications);
    const page = await ctx.newPage();
    page.on("pageerror", (e) => pageErrors.push({ viewer: label, during: outage ? "outage" : "running", text: String(e), expected: false }));
    page.on("console", (m) => {
      if (m.type() !== "error") return;
      const text = m.text();
      pageErrors.push({ viewer: label, during: outage ? "outage" : "running", text, expected: outage && OUTAGE_ERRORS.some((p) => p.test(text)) });
    });
    await page.goto(`${origin}/?hud=0&dpr=1${untilRest ? "&view=breach" : ""}`);
    viewers.push({ label, page });
  }
  for (const v of viewers) await v.page.waitForFunction(() => window.symbios?.ready === true, undefined, { timeout: READY_MILLIS, polling: 100 });
  const readyAt = Date.now();

  // ---- both viewers against the first runtime
  const before: Record<string, ViewerState> = {};
  for (const v of viewers) {
    const state = await viewerState(v.page, contracts);
    before[v.label] = state;
    // --until-rest compares at rest only: the script's first dig may land while the viewers load.
    if (!untilRest) compare(`${v.label} (first epoch)`, state, first);
    console.log(`${v.label}: ${JSON.stringify(state)}`);
    await v.page.screenshot({ path: join(out, `${v.label.replace(" ", "-")}-first.jpg`), type: "jpeg", quality: 80 });
  }
  // The snapshot is read again: blocks must not have moved while the viewers were read.
  const firstAgain = await snapshot(runtimePort);
  if (!untilRest && (firstAgain.blocks.fingerprint !== first.blocks.fingerprint || firstAgain.epoch !== first.epoch)) fail(`the runtime's blocks changed during the check: ${JSON.stringify(firstAgain)}`);
  report.first = before;

  // ---- the script run to rest (--until-rest): flow events, the falls and both viewers at rest
  if (untilRest) {
    const watch = new ScriptWatch(runtimePort);
    const { script, completed } = watch;
    const exportedLakeFalls = (await fallsInBlocks(runtimePort)).filter((k) => k.endsWith(",wb_river_11") && k.split(",")[1] === "27");
    const edits: { seq: number; tick: number; cause: string; plant: boolean; prefix: boolean }[] = [];
    let lastFlowAt = 0;
    let doneAt = 0;
    let flows = 0;
    let lowest = Infinity;
    const [a] = viewers;
    const emitters: Record<string, unknown> = {};
    const drawn: Record<string, unknown> = {};
    // Before the lake's dig: the export's falls (the pond's breach opens none).
    emitters.start = await fallsState(a!.page);
    let drained: { seq: number; levelMm: number } | undefined;
    let closed: { seq: number; falls: string[] } | undefined;
    let refilled: { seq: number; levelMm: number } | undefined;
    let drainedDone = false;
    let closedDone = false;
    let refilledDone = false;
    /** --restart-mid-drain: the restart at the drained moment, once it happened. */
    let restarted: Restart | undefined;
    const started = Date.now();
    await until("the island to come to rest", REST_MILLIS, async () => {
      await watch.poll((e) => {
        const p = e.payload;
        if (p.type === "blocks_changed") {
          edits.push({ seq: e.seq, tick: e.tick, cause: p.cause,
            plant: !!p.plants, prefix: !!p.plants && p.plants.part + 1 < p.plants.parts });
          if (p.cause === "flow") {
            flows++;
            lastFlowAt = Date.now();
            const lake = p.water.bodies.find((b) => b.id === "wb_lake");
            if (lake !== undefined) {
              lowest = Math.min(lowest, lake.levelMm);
              const falls = lake.falls.map((f) => `${f.at.x},${f.at.y},${f.at.z},${f.to}`);
              if (drained === undefined && lake.levelMm <= DRAINED_MM) drained = { seq: e.seq, levelMm: lake.levelMm };
              if (closed === undefined && drained !== undefined && !exportedLakeFalls.some((k) => falls.includes(k))) closed = { seq: e.seq, falls };
              if (refilled === undefined && drained !== undefined && lake.levelMm > DRAINED_MM) refilled = { seq: e.seq, levelMm: lake.levelMm };
            }
          }
        }
      });
      if (drained !== undefined && !drainedDone) {
        drainedDone = true;
        await reached(a!.page, drained.seq);
        await a!.page.screenshot({ path: join(out, "breach-drained.png"), type: "png" });
        const state = await fallsState(a!.page);
        emitters.drained = { ...drained, ...state };
        console.log(`breach-drained.png: wb_lake at ${drained.levelMm} mm from event ${drained.seq}, read at event ${state.eventCursor}; viewer A ${JSON.stringify(emitters.drained)}`);
        drawn.drained = await sampleDrawn("drained", viewers, drained.seq);
        if (restartMidDrain) {
          restarted = await restart(bin, runtimePort, viewers, first.epoch);
          // The outage is not quiet: rest counts from the restart at the earliest.
          lastFlowAt = Date.now();
          report.restart = { atEvent: drained.seq, lakeMm: drained.levelMm, whileDown: restarted.whileDown, restartedMillis: restarted.restartedMillis, snapshot: restarted.snapshot, convergedMillis: Object.fromEntries(viewers.map((v, k) => [v.label, restarted!.converged[k]!.millis])), restoredLog: restarted.restoredLog };
        }
      }
      if (closed !== undefined && !closedDone) {
        closedDone = true;
        await reached(a!.page, closed.seq);
        const state = await fallsState(a!.page);
        emitters.exportedLakeFallsClosed = { ...closed, ...state };
        console.log(`the lake's ${exportedLakeFalls.length} exported y27 falls are closed from event ${closed.seq}, read at event ${state.eventCursor}; viewer A ${JSON.stringify(emitters.exportedLakeFallsClosed)}`);
        drawn.closed = await sampleDrawn("the exported falls closed", viewers, closed.seq);
      }
      if (refilled !== undefined && !refilledDone) {
        refilledDone = true;
        drawn.refilled = { ...refilled, viewers: await sampleDrawn(`refilled to ${refilled.levelMm} mm`, viewers, refilled.seq) };
      }
      if (watch.stopped !== undefined) return true;
      // Quiet counts from the later of the last flow event and the script's end: the walk between
      // the pond and the lake is a long quiet spell that is not rest.
      if (doneAt === 0 && watch.done) doneAt = Date.now();
      return doneAt > 0 && flows > 0 && Date.now() - Math.max(lastFlowAt, doneAt) >= QUIET_MILLIS ? true : undefined;
    }).catch((e: unknown) => fail(`rest: ${String(e)} (${completed.size} of ${script.length} completed, ${flows} flow events)`));
    if (watch.stopped !== undefined) fail(`script stopped: ${watch.stopped}`);
    const { lastSeq } = watch;
    if (drained === undefined) fail(`no flow event showed wb_lake at ${DRAINED_MM} mm or less (lowest ${lowest})`);
    if (refilled === undefined) fail(`no flow event showed wb_lake above ${DRAINED_MM} mm after the drain`);
    report.script = { file: SCRIPT, commands: script.length, completed: completed.size, events: lastSeq, flows, blocksChanged: edits.length, firstEdits: edits.slice(0, 8), lastEdit: edits.at(-1), lakeLowestMm: lowest, waitedMillis: Date.now() - started };
    console.log(`script: ${completed.size} of ${script.length} commands completed; ${edits.length} blocks_changed (${flows} flow), last event ${lastSeq}; lake lowest ${lowest} mm; at rest after ${Date.now() - started} ms`);
    for (const v of viewers) await reached(v.page, lastSeq).catch(() => fail(`${v.label}: its sync did not reach event ${lastSeq}`));
    await delay(HEARTBEAT_WAIT_MILLIS);
    const rest = await snapshot(runtimePort);
    const restFalls = await fallsInBlocks(runtimePort);
    report.restSnapshot = { ...rest, falls: restFalls };
    console.log(`at rest: blocks ${JSON.stringify(rest.blocks)}, event cursor ${rest.eventCursor}, ${restFalls.length} falls in /blocks`);
    if (restartMidDrain && restarted === undefined) fail("--restart-mid-drain: the runtime was never restarted");
    if (restarted !== undefined && rest.epoch !== restarted.snapshot.epoch) fail(`at rest: epoch ${rest.epoch}, not the restarted ${restarted.snapshot.epoch}`);
    /** One baseline and one block download per epoch the viewers saw. */
    const epochs = restarted === undefined ? 1 : 2;
    const atRest: Record<string, unknown> = {};
    const restSurfaces = await surfacesInBlocks(runtimePort);
    const restDrawn: Record<string, unknown> = {};
    for (const v of viewers) {
      const state = await viewerState(v.page, contracts);
      compare(`${v.label} (at rest)`, state, rest);
      const d = await drawState(v.page);
      compareDrawn(`${v.label} (at rest)`, d);
      const differ = [...new Set([...Object.keys(d.implied), ...Object.keys(restSurfaces)])].filter((id) => JSON.stringify(d.implied[id]) !== JSON.stringify(restSurfaces[id]));
      if (differ.length > 0) fail(`${v.label} (at rest): the surface its store implies differs from the one /blocks implies for ${differ.join(", ")}`);
      const { implied: _implied, ...kept } = d;
      restDrawn[v.label] = kept;
      console.log(`${v.label} (at rest): ${d.labelMismatches} of ${d.labelledCells} labels differ; draws ${d.drawnColumns} columns, implies ${d.impliedColumns} (${d.missing} missing, ${d.extra} extra, ${d.wrongHeight} wrong height); /blocks implies the same surface for ${Object.keys(restSurfaces).length - differ.length} of ${Object.keys(restSurfaces).length} bodies`);
      const falls = await fallsState(v.page);
      const missing = restFalls.filter((k) => !falls.keys.includes(k));
      const extra = falls.keys.filter((k) => !restFalls.includes(k));
      if (missing.length > 0 || extra.length > 0) fail(`${v.label}: falls rig misses [${missing.join(" ")}] and draws [${extra.join(" ")}] beyond /blocks`);
      const pubs = await publications(v.page);
      if (pubs[0]?.kind !== "baseline") fail(`${v.label}: its first publication is ${pubs[0]?.kind ?? "missing"}, not a baseline`);
      // After a restart the viewer's baseline is its new epoch's: rebase every count on it.
      const at = pubs.findLastIndex((p) => p.kind === "baseline");
      const baseline = at >= 0 ? pubs[at] : undefined;
      const baselines = pubs.filter((p) => p.kind === "baseline").length;
      if (baselines !== epochs) fail(`${v.label}: ${baselines} baselines, want ${epochs} (one per epoch): ${JSON.stringify(pubs.filter((p) => p.kind !== "edit"))}`);
      if (baseline !== undefined && baseline.epoch !== rest.epoch) fail(`${v.label}: its last baseline is in epoch ${baseline.epoch}, not ${rest.epoch}`);
      const later = pubs.slice(at + 1);
      const reloads = later.filter((p) => p.kind !== "edit").length;
      if (reloads !== 0) fail(`${v.label}: ${reloads} reloads or baselines after its baseline: ${JSON.stringify(later.filter((p) => p.kind !== "edit"))}`);
      checkPublications(v.label, later, edits.filter(e => e.seq > (baseline?.eventCursor ?? Infinity)));
      if (state.downloads !== epochs) fail(`${v.label}: ${state.downloads} block downloads, want ${epochs}`);
      atRest[v.label] = { ...state, falls: { emitters: falls.emitters, cubes: falls.cubes }, baselines, baselineEpoch: baseline?.epoch, baselineCursor: baseline?.eventCursor, editsApplied: later.length, reloads };
      console.log(`${v.label}: ${baselines} baselines, the last at event ${baseline?.eventCursor}, ${later.length} edits applied live after it, ${reloads} reloads; falls ${falls.emitters} emitters, ${falls.cubes} cubes (/blocks ${restFalls.length}); ${JSON.stringify(state)}`);
    }
    emitters.rest = await fallsState(a!.page);
    await a!.page.screenshot({ path: join(out, "breach-rest.png"), type: "png" });
    const restAgain = await snapshot(runtimePort);
    if (JSON.stringify(restAgain) !== JSON.stringify(rest)) fail(`the runtime moved while the viewers were read: ${JSON.stringify(restAgain)}`);
    report.emitters = emitters;
    report.atRest = atRest;
    report.drawn = { ...drawn, rest: restDrawn, restSurfacesInBlocks: Object.keys(restSurfaces).length };
  }

  if (!untilRest) {
    // ---- the script's edits, applied live by both viewers
    const watch = new ScriptWatch(runtimePort);
    const { script, completed } = watch;
    const edits: { seq: number; tick: number; wallUnixMillis: number; cause: string; plant: boolean; prefix: boolean }[] = [];
    const scriptStarted = Date.now();
    await until("the script to complete", SCRIPT_MILLIS, async () => {
      await watch.poll((e) => {
        const p = e.payload;
        if (p.type === "blocks_changed") edits.push({ seq: e.seq, tick: e.tick, wallUnixMillis: e.wallUnixMillis, cause: p.cause,
            plant: !!p.plants, prefix: !!p.plants && p.plants.part + 1 < p.plants.parts });
      });
      return watch.stopped !== undefined || watch.done ? true : undefined;
    }).catch((e: unknown) => fail(`script: ${String(e)} (${completed.size} of ${script.length} completed)`));
    if (watch.stopped !== undefined) fail(`script stopped: ${watch.stopped}`);
    const { lastSeq } = watch;
    const firstEdit = edits[0];
    report.script = { commands: script.length, completed: completed.size, events: lastSeq, edits, waitedMillis: Date.now() - scriptStarted };
    console.log(`script: ${completed.size} of ${script.length} commands completed; ${edits.length} blocks_changed, first seq ${firstEdit?.seq} (tick ${firstEdit?.tick}), last event ${lastSeq}`);
    if (firstEdit === undefined) fail("the script made no blocks_changed");
    else {
      const margin = firstEdit.wallUnixMillis - readyAt;
      report.readyBeforeFirstEditMillis = margin;
      console.log(`both viewers were ready ${margin} ms before the first blocks_changed`);
    }
    // Every event reaches each viewer, then one heartbeat follows.
    for (const v of viewers) {
      await v.page
        .waitForFunction((seq) => (window.symbios!.sync.status.eventCursor ?? 0) >= seq, lastSeq, { timeout: 30_000, polling: 100 })
        .catch(() => fail(`${v.label}: its sync did not reach event ${lastSeq}`));
    }
    await delay(HEARTBEAT_WAIT_MILLIS);
    const edited = await snapshot(runtimePort);
    const cleared = await clearedInBlocks(runtimePort);
    report.editedSnapshot = { ...edited, cleared };
    console.log(`after the script: blocks ${JSON.stringify(edited.blocks)}, event cursor ${edited.eventCursor}, cleared [${cleared.join(",")}]`);
    if (cleared.length === 0) fail("/blocks lists no cleared scenery after the script");
    const live: Record<string, unknown> = {};
    for (const v of viewers) {
      const state = await viewerState(v.page, contracts);
      compare(`${v.label} (after the script)`, state, edited);
      const scenery = await sceneryState(v.page);
      compareScenery(`${v.label} (after the script)`, scenery, cleared);
      const pubs = await publications(v.page);
      const baseline = pubs[0];
      if (baseline?.kind !== "baseline") fail(`${v.label}: its first publication is ${baseline?.kind ?? "missing"}, not a baseline`);
      else if (firstEdit !== undefined && baseline.eventCursor >= firstEdit.seq) {
        fail(`${v.label}: its baseline holds events to ${baseline.eventCursor}, not below the first blocks_changed ${firstEdit.seq}: it downloaded the edits instead of applying them live`);
      }
      const later = pubs.slice(1);
      const reloads = later.filter((p) => p.kind !== "edit").length;
      if (reloads !== 0) fail(`${v.label}: ${reloads} reloads or baselines after its baseline: ${JSON.stringify(later.filter((p) => p.kind !== "edit"))}`);
      checkPublications(v.label, later, edits);
      if (state.downloads !== 1) fail(`${v.label}: ${state.downloads} block downloads, want 1`);
      live[v.label] = { ...state, scenery, baselineCursor: baseline?.eventCursor, publications: pubs.map((p) => `${p.kind}@${p.eventCursor}`) };
      console.log(`${v.label}: baseline at event ${baseline?.eventCursor}, ${later.length} edits applied live, ${reloads} reloads; hides ${scenery.hidden}; ${JSON.stringify(state)}`);
      await v.page.screenshot({ path: join(out, `${v.label.replace(" ", "-")}-edited.jpg`), type: "jpeg", quality: 80 });
    }
    const editedAgain = await snapshot(runtimePort);
    if (JSON.stringify(editedAgain) !== JSON.stringify(edited)) fail(`the runtime moved while the viewers were read: ${JSON.stringify(editedAgain)}`);
    report.edited = live;

    // ---- restart: a new process is a new epoch
    const restarted = await restart(bin, runtimePort, viewers, first.epoch);
    const second = restarted.snapshot;
    report.whileDown = restarted.whileDown;
    report.secondSnapshot = second;
    report.restart = { restartedMillis: restarted.restartedMillis, restoredLog: restarted.restoredLog };
    // A restored store resumes the world as it was before the stop.
    if (storeDir !== "" && second.blocks.fingerprint !== edited.blocks.fingerprint) {
      fail(`the restored runtime's block fingerprint ${second.blocks.fingerprint} is not the pre-stop ${edited.blocks.fingerprint}`);
    }
    const converged = restarted.converged;
    const after: Record<string, ViewerState & { convergedMillis: number }> = {};
    for (const [k, v] of viewers.entries()) {
      const c = converged[k]!;
      const state = await viewerState(v.page, contracts);
      after[v.label] = { ...state, convergedMillis: c.millis };
      compare(`${v.label} (new epoch)`, state, second);
      if (storeDir !== "" && state.recomputedFingerprint !== edited.blocks.fingerprint) {
        fail(`${v.label} (new epoch): recomputed fingerprint ${state.recomputedFingerprint} is not the pre-stop ${edited.blocks.fingerprint}`);
      }
      // A cold restart (memory) starts the script again, its first edit about 30 s away; a restored
      // one resumes it through dedupe, with no new edit.
      compareScenery(`${v.label} (new epoch)`, await sceneryState(v.page), await clearedInBlocks(runtimePort));
      if (state.downloads <= before[v.label]!.downloads) fail(`${v.label}: no new block download (${before[v.label]!.downloads} -> ${state.downloads})`);
      console.log(`${v.label}: converged ${c.millis} ms after the restart; ${JSON.stringify(state)}`);
      await v.page.screenshot({ path: join(out, `${v.label.replace(" ", "-")}-second.jpg`), type: "jpeg", quality: 80 });
    }
    report.second = after;
  }
} catch (e) {
  fail(`check aborted: ${(e as Error).stack ?? String(e)}`);
} finally {
  await browser?.close().catch(() => undefined);
  await vite?.close().catch(() => undefined);
  await stopRuntime().catch(() => undefined);
  rmSync(work, { recursive: true, force: true });
}

const unexpected = pageErrors.filter((e) => !e.expected);
for (const e of unexpected) fail(`${e.viewer}: console error (${e.during}): ${e.text}`);
report.pageErrors = pageErrors;
report.runtimeLogTail = runtimeLog.slice(-20);
report.failures = failures;
writeFileSync(join(out, "report.json"), `${JSON.stringify(report, null, 2)}\n`);
console.log(`wrote ${join(out, "report.json")}; ${pageErrors.length} console errors (${pageErrors.length - unexpected.length} expected while the runtime was down); ${failures.length} failures`);
process.exit(failures.length > 0 ? 1 : 0);
