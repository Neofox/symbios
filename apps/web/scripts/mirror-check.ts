// Agreement check run by scripts/smoke.sh against a live runtime (block world plan 8): two viewers,
// each with the page's own stream driver, block sync, verified store and Ground, follow one world while
// its script digs, builds and lets water flow. No browser: nothing up to the drawn world needs one.
//
//   SMOKE_RUNTIME_URL=http://… node scripts/mirror-check.ts --script <commands.json> [--restarts N] [--flow]
//
// Again and again it downloads /blocks and finds the store each viewer had at that same moment. There,
// every chunk fingerprint, recomputed from the cells and wet bits the viewer holds, and every water body
// must equal the runtime's. --restarts N expects the runtime to be killed and restarted N times on its
// store meanwhile: both viewers must reach each new epoch by themselves. --flow expects water in motion:
// some of the agreements must be of different water levels.
// Fails on a disagreement, on a full reload (the viewers must have followed every edit), and on time-out.
import { readFile } from "node:fs/promises";
import { basename } from "node:path";
import { type BlockWorld, CHUNK_CELLS, chunkFingerprint, parse, verifyFingerprints } from "@symbios/contracts";
import islandManifest from "../../../worlds/island/manifest.json" with { type: "json" };
import { ObserverClient } from "../src/observer.ts";
import { Ground } from "../src/scene/blocks/ground.ts";
import type { BlockStore } from "../src/scene/blocks/store.ts";
import { liveSession } from "../src/scene/stream/ws.ts";

const runtimeUrl = process.env.SMOKE_RUNTIME_URL!;
const option = (name: string): string | undefined => {
  const i = process.argv.indexOf(`--${name}`);
  return i < 0 ? undefined : process.argv[i + 1];
};
const scriptFile = option("script")!;
const restarts = Number(option("restarts") ?? "0");
const flow = process.argv.includes("--flow");

const WORLD = "wld_island";
const TIMEOUT_MILLIS = 120_000;
/** Published stores a viewer remembers, to be asked about a moment just past. */
const REMEMBERED = 600;
const { blocks: rules } = parse("WorldManifest", islandManifest);
const script = (JSON.parse(await readFile(scriptFile, "utf8")) as unknown[]).map((c) => parse("ActionCommand", c));
const name = basename(scriptFile, ".json");
const wait = (millis: number) => new Promise((resolve) => setTimeout(resolve, millis));

/** What waiting longer will not mend. */
class Failed extends Error {}

function check(cond: unknown, msg: string): asserts cond {
  if (!cond) throw new Error(`mirror (${name}): ${msg}`);
  console.log(`  ok  mirror (${name}): ${msg}`);
}

/** One page, up to the world it would draw. */
class Viewer {
  readonly label: string;
  readonly epochs: (string | undefined)[] = [];
  readonly published = { baseline: 0, edit: 0, reload: 0 };
  ground: Ground | undefined;
  /** The stores it published lately, by the fingerprint of the whole world. */
  readonly #stores = new Map<string, BlockStore>();
  readonly #session;
  readonly #clock;

  constructor(label: string) {
    this.label = label;
    this.#session = liveSession({ worldId: WORLD, client: new ObserverClient(runtimeUrl), rules, origin: runtimeUrl });
    const { driver, sync, transport } = this.#session;
    sync.subscribe({
      publish: (pub) => {
        this.published[pub.kind]++;
        if (pub.kind === "baseline") this.epochs.push(pub.store.epoch);
        // As the scene does (island-scene.ts): an edit is labelled from the last ground, anything else anew.
        this.ground = pub.kind === "edit" && this.ground ? this.ground.update(pub) : Ground.fromStore(pub.store, rules);
        this.#stores.set(`${pub.store.epoch} ${pub.store.fingerprint}`, pub.store);
        if (this.#stores.size > REMEMBERED) this.#stores.delete(this.#stores.keys().next().value!);
      },
    });
    // What the page does on every frame (dev/main.ts, island-scene.ts).
    this.#clock = setInterval(() => {
      const now = performance.now();
      for (const message of transport.pump(now)) driver.receive(message, now);
      driver.tick(now);
    }, 1000 / 60);
    transport.start();
  }

  get status(): string {
    const { driver, sync, transport } = this.#session;
    return `${this.label}: stream ${driver.info.phase} (${transport.status.detail}), blocks ${sync.status.state} (${sync.status.detail})`;
  }

  /** The store it had when the runtime's world was `world`, waiting for it to catch up. */
  async at(world: BlockWorld): Promise<BlockStore | undefined> {
    const key = `${world.epoch} ${world.fingerprint}`;
    for (let i = 0; i < 100 && !this.#stores.has(key); i++) await wait(50);
    return this.#stores.get(key);
  }

  stop(): void {
    clearInterval(this.#clock);
    this.#session.detach();
  }
}

/** Every chunk a viewer holds, fingerprinted anew from its cells, against the runtime's, and every body. */
function compare(viewer: Viewer, store: BlockStore, world: BlockWorld): void {
  const theirs = new Map(world.chunks.map((c) => [c.i, c.fingerprint]));
  const air = chunkFingerprint(new Uint16Array(CHUNK_CELLS), null);
  const wrong: number[] = [];
  for (let i = 0; i < store.chunkCount; i++) {
    const c = store.chunk(i);
    const mine = chunkFingerprint(c.cells ?? new Uint16Array(CHUNK_CELLS).fill(c.uniform!), c.wet);
    if (mine !== (theirs.get(i) ?? air)) wrong.push(i);
  }
  if (wrong.length) throw new Error(`mirror (${name}): ${viewer.label} differs in chunks ${wrong.slice(0, 8).join(", ")} (${wrong.length})`);
  const mine = JSON.stringify(sorted(store.water)), runtime = JSON.stringify(sorted(world.water));
  if (mine !== runtime) throw new Error(`mirror (${name}): ${viewer.label} differs in its water bodies`);
}
const sorted = (water: readonly { id: string }[]) =>
  [...water].sort((a, b) => (a.id < b.id ? -1 : 1)).map((b) => Object.fromEntries(Object.entries(b).sort(([a], [c]) => (a < c ? -1 : 1))));

/** Which body the ground says each water cell belongs to must be what labelling the store anew says. */
function labelsAgree(viewer: Viewer): boolean {
  const mine = viewer.ground!, fresh = Ground.fromStore(mine.store, rules);
  for (let i = 0; i < mine.store.chunkCount; i++) {
    const a = mine.waterLabels(i), b = fresh.waterLabels(i);
    for (let k = 0; k < CHUNK_CELLS; k++) {
      const x = a?.[k] ? mine.labelBody(a[k]!)?.id : undefined, y = b?.[k] ? fresh.labelBody(b[k]!)?.id : undefined;
      if (x !== y) return false;
    }
  }
  return true;
}

const observer = new ObserverClient(runtimeUrl);
const viewers = [new Viewer("viewer A"), new Viewer("viewer B")];
const started = Date.now();
try {
  const open = new Set(script.map((c) => c.commandId));
  const epochs = new Set<string>();
  const levels = new Set<string>();
  let cursor = 0, agreements = 0, edited = 0, settled = false;
  while (!settled) {
    if (Date.now() - started > TIMEOUT_MILLIS) throw new Error(`mirror (${name}): timed out; ${viewers.map((v) => v.status).join("; ")}; commands left: ${[...open].join(", ")}`);
    let world: BlockWorld;
    try {
      for (const event of await observer.backfill(WORLD, cursor)) {
        cursor = event.seq;
        if (event.payload.type === "world_started") epochs.add(event.payload.epoch);
        if (event.payload.type !== "action_status_changed") continue;
        const { commandId, status } = event.payload;
        if (status === "completed") open.delete(commandId);
        else if (open.has(commandId) && !["accepted", "running"].includes(status)) throw new Failed(`mirror (${name}): ${commandId} ended ${status}`);
      }
      world = await observer.blocks(WORLD, { epoch: (await observer.snapshot(WORLD)).epoch! });
    } catch (e) {
      // Between the kill and the restart nothing answers.
      if (e instanceof Failed || restarts === 0) throw e;
      await wait(200);
      continue;
    }
    verifyFingerprints(world);
    const stores = await Promise.all(viewers.map((v) => v.at(world)));
    // A download may meet a restart, or a step the stream folded into the next. The next one will do.
    if (stores.every((s) => s !== undefined)) {
      stores.forEach((s, i) => compare(viewers[i]!, s, world));
      agreements++;
      if (viewers.every((v) => v.published.edit > 0)) edited++;
      levels.add(world.water.map((b) => `${b.id}=${b.levelMm}`).sort().join());
      settled = open.size === 0 && epochs.size === restarts + 1 && epochs.has(world.epoch!) && viewers.every((v) => v.epochs.at(-1) === world.epoch) && edited >= 5;
    }
    await wait(250);
  }
  check(open.size === 0, `every command of the script completed (${script.length})`);
  check(edited >= 5, `both viewers' chunks and water equalled the runtime's at ${agreements} moments, ${edited} of them after edits`);
  if (flow) check(levels.size >= 3, `the water was at ${levels.size} different states among them`);
  for (const v of viewers) {
    check(v.published.reload === 0 && v.published.baseline === restarts + 1, `${v.label} followed ${v.published.edit} edits live, with ${v.published.baseline} download${restarts ? "s, one an epoch," : ""} and no reload`);
    check(labelsAgree(v), `${v.label} assigns every water cell to the right body`);
  }
} finally {
  for (const v of viewers) v.stop();
}
console.log(`mirror (${name}): passed in ${((Date.now() - started) / 1000).toFixed(1)} s`);
