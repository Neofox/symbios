/** Observe a verified W6 trip and a separate live, restartable bootstrap.
 * Run from apps/web with absolute --results DIR --out NEW_DIR. */
import assert from "node:assert/strict";
import { execFileSync, spawn, type ChildProcess } from "node:child_process";
import { once } from "node:events";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { isAbsolute, join, resolve } from "node:path";
import { setTimeout as wait } from "node:timers/promises";
import { parseArgs } from "node:util";
import { parse, type BlockPos, type WorldSnapshot } from "@symbios/contracts";
import { chromium, type Browser, type Page } from "playwright-core";
import type { Light, LineSegments, InstancedMesh } from "three";
import { createServer as viteServer, type ViteDevServer } from "vite";
import { ObserverClient } from "../../observer.ts";
import type { CameraView } from "../render/camera.ts";
import type { LabTransport } from "../stream/lab.ts";

const { values } = parseArgs({ options: { results: { type: "string" }, out: { type: "string" } } });
const results = values.results ?? "",
  out = values.out ?? "";
assert(isAbsolute(results) && isAbsolute(out), "use --results DIR --out NEW_DIR with absolute paths");
const repo = resolve(import.meta.dirname, "../../../../..");
const web = join(repo, "apps/web");
const world = "wld_island",
  script = "scripts/examples/workshop.json";
const actor = "ent_000001",
  kiln = "ent_000005",
  load = "cmd_trial0099";
const report: Record<string, unknown> = {};
const errors: string[] = [];
const loopback = (port: number) => `http://127.0.0.1:${port}`;
const save = (name: string, data: unknown) => writeFileSync(join(out, name), JSON.stringify(data, null, 2) + "\n");

async function port() {
  const socket = createServer().listen(0, "127.0.0.1");
  await once(socket, "listening");
  const addr = socket.address();
  socket.close();
  assert(addr && typeof addr === "object");
  return addr.port;
}

async function launch(bin: string, args: string[], url: string, env: NodeJS.ProcessEnv = {}) {
  const service = spawn(join(work, bin), args, {
    cwd: repo,
    env: { PATH: process.env.PATH, HOME: process.env.HOME, ...env },
    stdio: "inherit",
  });
  children.add(service);
  for (let i = 0; i < 300; i++) {
    assert(service.exitCode === null && service.signalCode === null, bin + " exited");
    const response = await fetch(url).catch(() => undefined);
    await response?.body?.cancel();
    if (response?.ok) return service;
    await wait(100);
  }
  throw Error("Timeout starting " + bin);
}

async function stop(service: ChildProcess) {
  if (service.exitCode !== null || service.signalCode !== null) return;
  const exited = once(service, "exit");
  const timeout = setTimeout(() => service.kill("SIGKILL"), 12000);
  service.kill("SIGTERM");
  try {
    await exited;
  } finally {
    clearTimeout(timeout);
  }
}

async function pageFor(browser: Browser, origin: string, lab = false) {
  const page = await browser.newPage({ viewport: { width: 1280, height: 720 }, deviceScaleFactor: 1 });
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => {
    if (m.type() === "error" && !(restarting && m.text().includes("/stream"))) errors.push(m.text());
  });
  await page.goto(origin + "/?quality=high&dpr=1&hud=0" + (lab ? "&stream=lab&inspection=0" : ""));
  await page.waitForFunction(() => window.symbios?.ready, undefined, { timeout: 90000 });
  if (lab) {
    assert.equal(await page.locator(".ecology").count(), 0);
    assert.equal(await page.evaluate(() => window.symbios!.scene.scene.children.filter((o) => o.type === "AmbientLight").length), 1);
  }
  return page;
}

// Recompute from all drawn cells as in check-live-blocks. Station jobs
// are deliberately outside the block hash, so compare those separately.
async function projection(page: Page) {
  return page.evaluate(
    async (path) => {
      const { chunkFingerprint, worldFingerprint, CHUNK_CELLS } = (await import(
        /* @vite-ignore */ path
      )) as typeof import("@symbios/contracts");
      const { driver, sync, scene } = window.symbios!;
      const blocks = scene.ground!.store;
      const sums = Array.from({ length: blocks.chunkCount }, (_, i) => {
        const c = blocks.chunk(i);
        return chunkFingerprint(c.cells ?? new Uint16Array(CHUNK_CELLS).fill(c.uniform!), c.wet);
      });
      if (blocks !== sync.store || blocks.epoch !== driver.store.epoch || sync.status.epoch !== blocks.epoch)
        throw Error("drawn epoch diverged");
      return {
        epoch: blocks.epoch,
        tick: driver.store.tick,
        cursor: sync.status.eventCursor,
        viewerFingerprint: worldFingerprint(sums, blocks.water, blocks.props, blocks.plants, blocks.snowColumns),
        fingerprint: blocks.fingerprint,
        placed: [...driver.store.entities.values()].filter((e) => e.placedItemType),
        warnings: [...scene.lib.warnings, ...scene.entities.warnings],
      };
    },
    "/@fs" + join(repo, "packages/contracts/src/index.ts"),
  );
}

async function agree(page: Page, s: WorldSnapshot) {
  await page.waitForFunction(
    ({ epoch, eventCursor }) => {
      const w = window.symbios!;
      return (
        w.ready &&
        w.driver.info.phase === "live" &&
        w.driver.store.epoch === epoch &&
        w.sync.status.state === "live" &&
        (w.sync.status.eventCursor ?? 0) >= eventCursor
      );
    },
    { epoch: s.epoch, eventCursor: s.eventCursor },
    { timeout: 60000 },
  );
  const view = await projection(page);
  assert.equal(view.epoch, s.epoch);
  assert.equal(view.viewerFingerprint, s.blocks.fingerprint);
  assert.equal(view.fingerprint, s.blocks.fingerprint);
  assert.deepEqual(
    view.placed,
    s.entities.filter((e) => e.placedItemType),
  );
  assert.deepEqual(view.warnings, []);
  return view;
}

async function checkLive(browser: Browser, origin: string, api: string) {
  const start = (fresh: boolean) =>
    launch("runtime", [], api + "/readyz", {
      SYMBIOS_ADDR: new URL(api).host,
      SYMBIOS_STORE: "file",
      SYMBIOS_STORE_DIR: join(work, "store"),
      SYMBIOS_TIME_SCALE: fresh ? "16" : "1",
      SYMBIOS_CHECKPOINT_EVERY_TICKS: "120",
      SYMBIOS_COMMAND_FILE: fresh ? script : "",
    });
  const snapshot = async () => parse("WorldSnapshot", await (await fetch(api + "/v1/worlds/" + world + "/snapshot")).json());
  const first = await start(true);
  for (const path of ["/start", "/fields", "/vegetation"]) assert.equal((await fetch(api + "/v1/lab" + path)).status, 404);
  const opening = await snapshot();
  const pages = await Promise.all([pageFor(browser, origin), pageFor(browser, origin)]);
  for (const p of pages) assert.equal(await p.evaluate(() => window.symbios!.driver.store.entities.has("ent_000002")), false);
  const commands = (JSON.parse(readFileSync(join(repo, script), "utf8")) as unknown[]).map((c) => parse("ActionCommand", c).commandId);
  const client = new ObserverClient(api);
  const completed: string[] = [];
  let cursor = 0;
  for (let n = 0; n < 500 && completed.length < commands.length; n++) {
    await wait(250);
    for (const e of await client.backfill(world, cursor)) {
      cursor = e.seq;
      const p = e.payload;
      if (p.type !== "action_status_changed") continue;
      assert(!["failed", "cancelled", "rejected"].includes(p.status), JSON.stringify(p));
      if (p.status === "completed") completed.push(p.commandId);
    }
  }
  assert.deepEqual(completed, commands);
  const before = await snapshot();
  assert.equal(before.epoch, opening.epoch);
  assert.deepEqual(
    before.entities.filter((e) => e.placedItemType).map((e) => e.placedItemType),
    ["station.workbench", "furniture.stool"],
  );
  const live = await Promise.all(pages.map((p) => agree(p, before)));
  restarting = true;
  await stop(first);
  const second = await start(false);
  const after = await snapshot();
  assert.notEqual(after.epoch, before.epoch);
  assert.equal(after.blocks.fingerprint, before.blocks.fingerprint);
  assert.deepEqual(
    after.entities.filter((e) => e.placedItemType),
    live[0]!.placed,
  );
  const restored = await Promise.all(pages.map((p) => agree(p, after)));
  restarting = false;
  report.live = { completed, live, restored };
  console.log("two live viewers", before.epoch, "→", after.epoch, after.blocks.fingerprint);
  for (const p of pages) await p.close();
  await stop(second);
}

const garden = { x: 264, y: 26, z: 278 };
const camera = (target: CameraView["target"], yaw: number, pitch: number, height: number): CameraView => ({
  target,
  yaw,
  pitch,
  height,
  perspective: true,
});
const loadView = camera([1.1, 7.48, 2.49], 0.53, 0.31, 3.27);
const dayView = camera([0.45, 7.47, 2.47], -2.09, 0.36, 3.18);
const pickupView = camera([1.15, 7.41, 2.68], 0.86, 0.47, 3.65);

async function seek(page: Page, tick: number, bed: BlockPos = garden) {
  await page.evaluate(
    ({ tick, bed }) => {
      const run = window.symbios!.transport as LabTransport;
      run.seek(tick);
      run.probe(bed);
    },
    { tick, bed },
  );
  await page.waitForFunction(
    ({ tick, bed }) => {
      const { scene, transport, sync } = window.symbios!;
      const run = transport as LabTransport,
        f = scene.fieldFrame,
        b = f?.vegetation?.support;
      return (
        run.error ||
        (!run.busy &&
          run.destination === undefined &&
          f?.tick === tick &&
          f.eventCursor === sync.status.eventCursor &&
          b?.x === bed.x &&
          b.y === bed.y &&
          b.z === bed.z &&
          document.querySelector<HTMLElement>("#scene-status")?.hidden)
      );
    },
    { tick, bed },
    { timeout: 120000 },
  );
  assert.equal(await page.evaluate(() => (window.symbios!.transport as LabTransport).error), undefined);
}

async function compose(page: Page, tick: number, view: CameraView, bed?: BlockPos) {
  await seek(page, tick, bed);
  await page.evaluate((view) => window.symbios!.scene.rig.go(view, true), view);
  await page.waitForFunction(() => {
    const { scene } = window.symbios!,
      probe = scene.fieldFrame?.probe;
    return probe?.status === "ok" && Math.abs(scene.clear * (1 - 0.75 * scene.clouds.cover) - probe.weather.daylight) < 0.004;
  });
  await wait(600); // settle the rig, shadows and animation crossfade
}

// The recorded observer runs at 1× inside each shot. Capture Chrome's
// rendered canvas, with the ticks and visible job states beside the video.
async function shot(page: Page, name: string, from: number, to: number, view: CameraView) {
  console.log(name, from, to);
  await compose(page, from, view);
  const { video, trace } = await page.evaluate(
    async ({ to, kiln, actor, hold }) => {
      const { scene, driver, transport } = window.symbios!,
        run = transport as LabTransport;
      const stream = scene.renderer.domElement.captureStream(30);
      const recorder = new MediaRecorder(stream, { mimeType: "video/webm;codecs=vp9", videoBitsPerSecond: 16000000 });
      const parts: Blob[] = [];
      recorder.ondataavailable = (e) => parts.push(e.data);
      const data = new Promise<string>((resolve, reject) => {
        recorder.onerror = () => reject(Error("recording failed"));
        recorder.onstop = () => {
          const reader = new FileReader();
          reader.onload = () => resolve(String(reader.result).split(",")[1]!);
          reader.readAsDataURL(new Blob(parts));
        };
      });
      const frames = [];
      const start = performance.now();
      recorder.start();
      run.speed = 1;
      run.playing = true;
      let ended: number | undefined;
      while (true) {
        const time = await new Promise<number>(requestAnimationFrame);
        if (run.error || time - start > 20000) throw Error(run.error ?? "playback stalled");
        const tick = driver.store.tick;
        const job = driver.store.entities.get(kiln)?.job;
        const variants = ["idle", "working", "ready"].filter((k) => scene.entities.object(kiln)?.getObjectByName(k)?.visible);
        const variant = job?.state === "running" ? "working" : (job?.state ?? "idle");
        if (variants.length !== 1 || variants[0] !== variant) throw Error("kiln mesh out of sync at " + tick);
        const c = driver.store.entities.get(actor)!;
        frames.push({
          ms: Math.round(time - start),
          tick,
          variant,
          load: job?.loadCommandId,
          action: c.activity?.commandId,
          clip: scene.entities.creature(actor)?.current,
          position: c.transform.position,
        });
        if (tick >= to) {
          run.pause();
          ended ??= time;
          if (time - ended >= hold) break;
        }
      }
      run.pause();
      recorder.stop();
      const video = await data;
      stream.getTracks().forEach((track) => track.stop());
      return { video, trace: frames };
    },
    { to, kiln, actor, hold: to === 72339 ? 600 : 0 },
  );
  writeFileSync(join(out, name + ".webm"), Buffer.from(video, "base64"));
  save(name + ".json", { from, to, view, trace });
  for (const f of trace) {
    const state = f.tick < 71560 || f.tick >= 72339 ? "idle" : f.tick < 72160 ? "working" : "ready";
    assert.equal(f.variant, state);
    assert.equal(f.load, state === "idle" ? undefined : load);
  }
  assert(trace.some((f) => f.tick === from) && trace.at(-1)?.tick === to);
  return { name, from, to, view, frames: trace.length, ms: trace.at(-1)!.ms };
}

async function pick(page: Page, id: string) {
  const result = await page.evaluate((id) => {
    const { scene, driver } = window.symbios!,
      e = driver.store.entities.get(id)!,
      root = scene.entities.object(id)!;
    const point = root.position.clone();
    let picked = false;
    for (const y of [0.6, 0.35, 0.9, 1.1, 1.3]) {
      point.copy(root.position);
      point.y += y;
      point.project(scene.rig.active);
      if (
        Math.abs(point.x) < 1 &&
        Math.abs(point.y) < 1 &&
        scene.pick(((1 + point.x) * innerWidth) / 2, ((1 - point.y) * innerHeight) / 2) === id
      ) {
        picked = true;
        break;
      }
    }
    return { picked, position: root.position.toArray(), yaw: root.rotation.y, entity: e };
  }, id);
  const { entity: e } = result,
    { x, y, z } = e.transform.position;
  assert.deepEqual(result.position, [x, y, z]);
  assert.equal(result.yaw, (e.construction!.rotation * Math.PI) / 2);
  assert(result.picked, "cannot pick " + e.assetId);
  return result;
}

async function checkRecording(browser: Browser, origin: string) {
  // Bind these particular cuts to the installed demonstration, not any
  // workshop with a coincidentally similar set of visible station IDs.
  const start = parse("LabStart", await (await fetch(origin + "/v1/lab/start")).json());
  assert.equal(start.experiment.caseId, "workshop");
  assert.equal(start.checkpoints?.at(-1)?.tick, 7215708);
  assert.equal(start.manifest.seed, 20261207);
  assert.deepEqual(
    readFileSync(join(results, "commands.jsonl")),
    readFileSync(join(repo, "docs/superpowers/evidence/2026-12-15-w6/commands.jsonl")),
  );
  report.run = start.runDigest;
  const p = await pageFor(browser, origin, true);
  const shots = [];
  for (const [name, from, to, view] of [
    ["01-load", 71539, 71579, loadView],
    ["02-bench", 71599, 71630, dayView],
    ["03-loom", 71647, 71668, camera([0.35, 7.41, 2.92], 1.08, 0.48, 3.45)],
    ["04-ready", 72152, 72168, pickupView],
    ["05-collect", 72316, 72339, camera([1.22, 7.43, 2.68], 0.69, 0.4, 3.56)],
  ] as const)
    shots.push(await shot(p, name, from, to, view));
  report.shots = shots;
  assert.equal(
    await p.evaluate(
      (actor) =>
        window.symbios!.driver.store.entities.get(actor)!.inventory!.items.find((i) => i.itemType === "material.charcoal")?.quantity,
      actor,
    ),
    1,
  );
  const q = await pageFor(browser, origin, true);
  await seek(p, 72159);
  await seek(q, 72160);
  const before = await projection(p);
  assert.equal(before.placed.find((e) => e.id === kiln)!.job!.state, "running");
  await seek(p, 72160);
  const ready = await projection(p);
  const restored = await projection(q);
  assert.equal(before.epoch, ready.epoch);
  assert.notEqual(ready.epoch, restored.epoch);
  // Snow lies on the island by now: the drawn chunks, bodies, props, plants and snow must hash to each
  // store's own fingerprint, and the replayed and the restored client must agree on it.
  assert.equal(ready.viewerFingerprint, ready.fingerprint);
  assert.equal(restored.viewerFingerprint, restored.fingerprint);
  assert.equal(ready.fingerprint, restored.fingerprint);
  assert.equal(ready.cursor, restored.cursor);
  assert.equal(ready.cursor, start.checkpoints!.find((c) => c.tick === 72160)!.eventCursor);
  assert.deepEqual(ready.placed, restored.placed);
  assert.deepEqual(ready.placed.find((e) => e.id === kiln)!.job, {
    recipeId: "recipe.charcoal_twig",
    loadCommandId: load,
    loadedTick: 71560,
    dueTick: 72160,
    state: "ready",
  });
  assert.equal(ready.placed.find((e) => e.assetId === "station.still")?.job?.state, "running");
  report.ready = { ready, restored };
  await q.close();
  await stills(p);
  await p.close();
}

async function stills(p: Page) {
  const captures = [];
  for (const [name, tick, view] of [
    ["day", 71607, dayView],
    ["firing", 71618, camera([0.42, 7.46, 2.58], -0.47, 0.31, 3.22)],
    ["ready", 72160, pickupView],
    ["night", 7215700, camera([0.85, 7.55, 2.75], 1.05, 0.4, 3.3)],
    ["sprout", 3117000, camera([4.25, 5.75, 11.3], -2.6, 0.6, 3.3)],
    ["young", 4062000, camera([4.25, 5.75, 11.3], -2.6, 0.6, 3.3)],
    ["mature", 6087000, camera([4.25, 5.75, 11.3], -2.6, 0.6, 3.3)],
    ["axe", 6132501, camera([-26.85, 8.3, 3.3], -2.56, 0.35, 3.4)],
    ["shelter", 6134308, camera([-5.63, 7.49, 4.93], -0.7, 0.36, 4.44)],
    ["rain", 6215000, camera([-5.3, 8.2, 5.3], 2.75, 0.48, 4.8)],
  ] as const) {
    console.log(name, tick);
    await compose(p, tick, view, name === "rain" ? { x: 245, y: 33, z: 266 } : garden);
    if (name === "day" || name === "night" || name === "rain") {
      await p.evaluate(async () => {
        window.symbios!.scene.metrics.reset();
        for (let i = 0; i < 181; i++) await new Promise(requestAnimationFrame);
      });
    }
    const state = await p.evaluate(
      ({ actor, kiln }) => {
        const { driver, scene } = window.symbios!;
        const f = scene.fieldFrame!,
          probe = f.probe;
        if (probe.status !== "ok") throw Error("missing support");
        const ground = scene.ground!,
          blocks = ground.store,
          c = driver.store.entities.get(actor)!;
        const torch = scene.entities.object("ent_000012")?.getObjectByName("flame_point") as Light | undefined;
        const rain = scene.scene.getObjectByName("regional rain") as LineSegments;
        const visible: string[] = [];
        scene.vegetation!.group.traverseVisible((o) => {
          const m = o as InstancedMesh;
          if (m.isInstancedMesh && m.userData.primary) visible.push(...m.userData.owners.slice(0, m.count));
        });
        const crops = ["scn_001512", "scn_001513", "scn_001514"].map((id) => ({
          id,
          visible: visible.includes(id),
          stage: blocks.plant(id)?.stage,
          sampled: f.plants.find((a) => a.ownerId === id)?.stage,
        }));
        const roof = ground.exterior(-5.25, 5.25);
        const hand = scene.entities.object(actor)!.getObjectByName("grip_r");
        const tool = hand?.children[0];
        const grip = scene.lib.definition("item.tool.axe")?.attachmentPoints.find((a) => a.name === "grip")?.position;
        const gap = hand && tool && grip ? hand.worldToLocal(tool.localToWorld(tool.position.clone().copy(grip))).length() : undefined;
        return {
          tick: f.tick,
          epoch: f.epoch,
          cursor: f.eventCursor,
          position: c.transform.position,
          action: c.activity,
          held: c.creature?.heldItem,
          gap,
          axe: !!tool?.getObjectByName("axe"),
          clip: scene.entities.creature(actor)?.current,
          probe,
          crops,
          roof: roof && blocks.materials[roof.material],
          roofTop: roof?.topY,
          torch: torch?.visible && torch.intensity,
          rainPoints: rain.visible ? rain.geometry.drawRange.count : 0,
          kiln: driver.store.entities.get(kiln)?.job?.state,
          metrics: scene.metrics.snapshot(scene.renderer),
          warnings: [...scene.entities.warnings, ...scene.lib.warnings],
        };
      },
      { actor, kiln },
    );
    await p.screenshot({ path: join(out, name + "-" + tick + ".png") });
    const picks = [];
    assert.deepEqual(state.warnings, []);
    switch (name) {
      case "day": {
        assert(state.probe.weather.daylight > 0);
        assert.equal(state.action?.commandId, "cmd_trial0101");
        assert.equal(state.clip, "craft");
        assert.equal(state.kiln, "running");
        const bench = await pick(p, "ent_000002");
        assert.equal(bench.entity.construction!.rotation, 1);
        picks.push(bench);
        break;
      }
      case "firing":
        assert.equal(state.kiln, "running");
        assert.equal(state.action?.targetEntityId, "ent_000002");
        break;
      case "ready":
        assert.equal(state.kiln, "ready");
        picks.push(await pick(p, kiln));
        break;
      case "night":
        assert.equal(state.probe.weather.daylight, 0);
        assert(state.torch && state.torch > 0);
        picks.push(await pick(p, "ent_000012"));
        break;
      case "sprout":
      case "young":
      case "mature":
        for (const crop of state.crops) {
          assert.equal(crop.stage, name);
          assert.equal(crop.sampled, name);
          assert(crop.visible, crop.id + " missing from the drawn vegetation");
        }
        break;
      case "axe":
        assert.equal(state.action?.kind, "clear");
        assert.equal(state.held, "tool.axe");
        assert.equal(state.clip, "work");
        assert(state.axe);
        assert(state.gap !== undefined && state.gap < 1e-6);
        break;
      case "shelter":
        assert.equal(state.roof, "thatch_roof");
        assert(state.roofTop! > state.position.y + 2);
        assert.deepEqual(state.position, { x: -5.25, y: 6.5, z: 5.25 });
        picks.push(await pick(p, "ent_000009"), await pick(p, "ent_000008"));
        break;
      case "rain":
        assert.equal(state.probe.sample.material, "thatch_roof");
        assert.equal(state.probe.weather.region, "southwest");
        assert.equal(state.probe.weather.variables.find((v) => v.variable === "precipitation_rate")?.value, 8);
        assert(state.rainPoints > 0 && state.probe.sample.filmMl > 0);
        break;
    }
    const { metrics, ...fields } = state;
    captures.push({ name, view, ...fields, picks, metrics: ["day", "night", "rain"].includes(name) ? metrics : undefined });
    save("stills.json", captures);
  }
}

mkdirSync(out);
const work = mkdtempSync(join(tmpdir(), "symbios-workshop-"));
const children = new Set<ChildProcess>();
let browser: Browser | undefined,
  vite: ViteDevServer | undefined,
  restarting = false;
try {
  for (const bin of ["runtime", "worldlab"])
    execFileSync("go", ["build", "-o", join(work, bin), "./cmd/" + bin], { cwd: repo, stdio: "inherit" });
  const api = loopback(await port());
  const labPort = await port();
  process.env.SYMBIOS_RUNTIME_URL = api;
  process.env.SYMBIOS_LAB_URL = loopback(labPort);
  const vitePort = await port();
  vite = await viteServer({
    root: web,
    configFile: join(web, "src/scene/dev/lab.vite.ts"),
    logLevel: "warn",
    server: { port: vitePort, host: "127.0.0.1", strictPort: true },
  });
  await vite.listen();
  browser = await chromium.launch({
    channel: "chrome",
    headless: true,
    args: [
      "--use-angle=metal",
      "--disable-background-timer-throttling",
      "--disable-renderer-backgrounding",
      "--disable-backgrounding-occluded-windows",
    ],
  });
  report.chrome = browser.version();
  const origin = loopback(vitePort);
  await checkLive(browser, origin, api);
  await launch(
    "worldlab",
    ["view", "-case", "workshop", "-port", String(labPort), "-results", results],
    loopback(labPort) + "/v1/lab/start",
  );
  await checkRecording(browser, origin);
  assert.deepEqual(errors, []);
  save("report.json", report);
} finally {
  if (errors.length) console.error(errors);
  await browser?.close().catch(console.error);
  await vite?.close().catch(console.error);
  await Promise.all([...children].map(stop));
  rmSync(work, { recursive: true, force: true });
}
