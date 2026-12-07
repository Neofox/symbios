import type { StreamMessage, WorldSnapshot } from "@symbios/contracts";
import { streamFixtures, WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { DayStream } from "../fixtures/day-stream.ts";
import { BOOKMARKS } from "../render/camera.ts";
import { IslandScene, type Quality } from "../render/island-scene.ts";
import { StreamDriver } from "../stream/driver.ts";
import { ReplayTransport } from "../stream/replay.ts";
import { validateTerrain } from "../terrain/terrain-data.ts";
import { Hud } from "./hud.ts";
import { bindCameraInput } from "./input.ts";

/**
 * 0B art-slice harness. Drives the renderer from @symbios/contracts fixtures
 * (or the synthetic day stream) through StreamTracker, exactly as the 1D
 * WebSocket will. URL parameters (all optional):
 *   stream=day|island-walk|revision-gap|epoch-change   view=island|creature|cabin|pond|garden
 *   seek=<sim seconds into the day stream>  rate=<replay speed>  quality=high|balanced|low
 *   dpr=<fixed pixel ratio>  hud=0  follow=1  cinematic=1  bench=<seconds>
 */

const params = new URLSearchParams(location.search);
const streamName = params.get("stream") ?? "day";
const base = "./";

declare global {
  interface Window {
    symbios?: {
      scene: IslandScene;
      driver: StreamDriver;
      transport: ReplayTransport;
      ready: boolean;
      bench?: unknown;
    };
  }
}

async function main(): Promise<void> {
  const canvas = document.querySelector<HTMLCanvasElement>("#scene")!;
  const response = await fetch(`${base}terrain/island.json`);
  if (!response.ok) throw new Error(`island terrain: HTTP ${response.status}`);
  const terrain = validateTerrain(await response.json());
  const dpr = params.get("dpr");
  const scene = new IslandScene({
    canvas,
    assetBase: base,
    terrain,
    quality: (params.get("quality") as Quality | null) ?? "high",
    ...(dpr ? { pixelRatio: Number(dpr) } : {}),
  });

  // ---- stream source
  let messages: readonly StreamMessage[];
  let resync: ((attempt: number) => WorldSnapshot | undefined) | undefined;
  let day: DayStream | undefined;
  let transport: ReplayTransport;
  const rate = Number(params.get("rate") ?? "1");
  if (streamName === "day") {
    day = new DayStream(terrain);
    const first = day.messages[1]!;
    const t0 = first.type === "snapshot" ? first.snapshot.simMillis : 0;
    const seek = Number(params.get("seek") ?? "0") * 1000;
    messages = seek > 0 ? day.from(t0 + seek) : day.messages;
    resync = () => day!.snapshotAt(transport.simAt(performance.now()));
  } else {
    messages = streamFixtures[streamName] ?? streamFixtures["island-walk"]!;
    // A fixture ends at its resync; answer with the shared snapshot in the new epoch, as a server would.
    const hello = [...messages].reverse().find((m) => m.type === "hello");
    resync = () => ({
      ...structuredClone(WorldSnapshotFixtures["island-midmorning"]!),
      epoch: hello?.type === "hello" ? hello.epoch : WorldSnapshotFixtures["island-midmorning"]!.epoch,
      revision: 200,
    });
  }
  transport = new ReplayTransport(messages, { rate, resyncSnapshot: (_r, n) => resync?.(n), history: day?.history ?? [] });
  const driver = new StreamDriver(transport);
  scene.attach(driver);
  await scene.init();

  // ---- camera
  const view = BOOKMARKS[params.get("view") ?? "island"] ?? BOOKMARKS.island!;
  scene.rig.go(view, true);
  const followCreature = () => {
    scene.rig.follow = {
      id: "ent_000001",
      get: () => {
        const o = scene.entities.object("ent_000001");
        return o ? [o.position.x, o.position.y, o.position.z] : undefined;
      },
    };
  };
  if (params.get("follow") === "1" || params.get("view") === "creature") followCreature();
  if (params.get("cinematic") === "1") {
    scene.rig.cinematic = true;
    followCreature();
  }

  // ---- HUD and controls
  const hud = new Hud(document.body);
  hud.visible = params.get("hud") !== "0" && params.get("cinematic") !== "1";
  const select = document.createElement("select");
  for (const n of ["day", "island-walk", "revision-gap", "epoch-change"]) {
    const o = document.createElement("option");
    o.value = n;
    o.textContent = `stream: ${n}`;
    o.selected = n === streamName;
    select.append(o);
  }
  select.onchange = () => {
    params.set("stream", select.value);
    params.delete("seek");
    location.search = params.toString();
  };
  hud.addControl(select);
  let dropped = false;
  hud.addButtons({
    "drop connection": {
      onClick: () => {
        const now = performance.now();
        if (!dropped) {
          transport.disconnect(now);
          driver.disconnected("socket closed (simulated)");
        } else transport.reconnect(now, driver.resumeParams(), true);
        dropped = !dropped;
      },
      active: () => dropped,
    },
    follow: {
      onClick: () => (scene.rig.follow ? (scene.rig.follow = undefined) : followCreature()),
      active: () => !!scene.rig.follow,
    },
    perspective: { onClick: () => scene.rig.togglePerspective(), active: () => scene.rig.goal.perspective },
    cutaway: {
      onClick: () => {
        scene.autoCutaway = false;
        scene.entities.setCutaway(!scene.entities.cutaway);
      },
      active: () => scene.entities.cutaway,
    },
    cinematic: {
      onClick: () => {
        scene.rig.cinematic = !scene.rig.cinematic;
        if (scene.rig.cinematic) followCreature();
      },
      active: () => scene.rig.cinematic,
    },
    fullscreen: { onClick: () => void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()) },
  });
  for (const [i, name] of Object.keys(BOOKMARKS).entries())
    hud.addButtons({
      [i < 9 ? `${i + 1} ${name}` : name]: {
        onClick: () => {
          scene.rig.follow = undefined;
          scene.rig.go(BOOKMARKS[name]!);
          if (name === "creature") followCreature();
        },
      },
    });

  bindCameraInput(canvas, scene.rig, (x, y) => {
    scene.selected = scene.pick(x, y);
  });
  addEventListener("keydown", (e) => {
    if (e.target instanceof HTMLSelectElement) return;
    const k = e.key.toLowerCase();
    if (k === "q") scene.rig.rotate(Math.PI / 4);
    else if (k === "e") scene.rig.rotate(-Math.PI / 4);
    else if (k === "f") scene.rig.follow ? (scene.rig.follow = undefined) : followCreature();
    else if (k === "p") scene.rig.togglePerspective();
    else if (k === "c") {
      scene.autoCutaway = false;
      scene.entities.setCutaway(!scene.entities.cutaway);
    } else if (k === "h") hud.visible = !hud.visible;
    else if (k === "g") void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen());
    else if (k === "tab") {
      e.preventDefault();
      scene.rig.cinematic = !scene.rig.cinematic;
      hud.visible = !scene.rig.cinematic;
      if (scene.rig.cinematic) followCreature();
    } else if (/^[1-9]$/.test(k)) {
      const name = Object.keys(BOOKMARKS)[Number(k) - 1]!;
      scene.rig.follow = undefined;
      scene.rig.go(BOOKMARKS[name]!);
      if (name === "creature") followCreature();
    } else if (k === "w" || k === "arrowup") scene.rig.pan(0, 0.05);
    else if (k === "s" || k === "arrowdown") scene.rig.pan(0, -0.05);
    else if (k === "a" || k === "arrowleft") scene.rig.pan(-0.05, 0);
    else if (k === "d" || k === "arrowright") scene.rig.pan(0.05, 0);
    hud.refreshButtons();
  });
  addEventListener("resize", () => scene.resize());

  // ---- loop
  let hudTimer = 0;
  const loop = (now: number) => {
    for (const m of transport.pump(now)) driver.receive(m, now);
    scene.frame(now);
    if (now - hudTimer > 250 && hud.visible) {
      hudTimer = now;
      const store = driver.store;
      hud.update({
        info: driver.info,
        tick: store.tick,
        timeOfDay: scene.timeOfDay,
        creature: store.entities.get("ent_000001"),
        events: store.recentEvents,
        metrics: scene.metrics.snapshot(scene.renderer),
        clip: scene.entities.creature("ent_000001")?.current,
        warnings: [...scene.lib.warnings, ...scene.entities.warnings],
        selected: scene.selected ? store.entities.get(scene.selected) : undefined,
        streamName,
      });
      hud.refreshButtons();
    }
    requestAnimationFrame(loop);
  };
  requestAnimationFrame(loop);
  window.symbios = { scene, driver, transport, ready: true };
}

main().catch((e: unknown) => {
  document.body.insertAdjacentHTML("beforeend", `<pre style="position:fixed;top:8px;left:8px;color:#a00;background:#fff8;padding:8px">${String((e as Error).stack ?? e)}</pre>`);
  throw e;
});
