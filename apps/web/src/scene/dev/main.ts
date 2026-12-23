/// <reference types="vite/client" />
import { parse, validate, type LabFrame, type LabStart } from "@symbios/contracts";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { ObserverClient } from "../../observer.ts";
import type { BlockSync } from "../blocks/sync.ts";
import { fetchRecordedWorld, RECORDED_WORLD_PATH } from "../fixtures/recorded-blocks.ts";
import { REPLAY_STREAMS, replaySession } from "../fixtures/replay-session.ts";
import { BOOKMARKS, type CameraView } from "../render/camera.ts";
import { IslandScene, type Quality } from "../render/island-scene.ts";
import type { StreamDriver } from "../stream/driver.ts";
import type { ReplayTransport } from "../stream/replay.ts";
import { liveSession, WsTransport } from "../stream/ws.ts";
import { labSession, LabTransport } from "../stream/lab.ts";
import { loadLabStart, resumeLab } from "../stream/field-session.ts";
import { sampleView } from "../render/field-overlay.ts";
import type { mountComparison } from "./comparison-panel.ts";
import { Hud } from "./hud.ts";
import { MindCard } from "./mind-panel.ts";
import { hasVegetationSamples, loadCharts } from "./vegetation-charts.ts";
import { calendarLabel } from "./readings.ts";
import { bindCameraInput } from "./input.ts";

/**
 * 0B harness. By default it observes the live runtime for wld_island over its WebSocket stream (hello,
 * snapshot, deltas, events and heartbeats), with event pages and the verified `/blocks` download
 * over HTTP, all through the same-origin `/v1` API. With `stream=lab` it drives a private
 * World Lab experiment through the lab dev server. Other streams replay a recording with the runtime
 * stopped: the synthetic day stream or a contract fixture, with the committed block export as the
 * recording's block download. URL parameters (all optional):
 *   stream=lab|day|island-walk|revision-gap|epoch-change|dig-a-hole|build-a-wall|breach-the-lake   view=island|home|creature|cottage|pond|garden|breach
 *   seek=<sim seconds into the day stream>  rate=<replay speed>  quality=high|balanced|low
 *   dpr=<fixed pixel ratio>  hud=0  follow=1  cinematic=1  bench=<seconds>
 *   inspection=0 (Lab only, hide field markers and use normal lighting)
 */

const params = new URLSearchParams(location.search);
const replayName = params.get("stream");

declare const __LAB_VIEWER__: boolean;
const labEnabled = import.meta.env.DEV && typeof __LAB_VIEWER__ !== "undefined" && __LAB_VIEWER__;
const experiment = labEnabled && replayName === "lab";
const live = replayName === null || (replayName === "lab" && !labEnabled);
const streamName = live ? "live" : replayName;
/** The live observer's world: explicit, never guessed. */
const LIVE_WORLD = "wld_island";
/** The creature that key 3 and F follow. */
const CREATURE = "ent_000001";
const base = "./";

declare global {
  interface Window {
    symbios?: {
      readonly mode: "live" | "replay" | "lab";
      scene: IslandScene;
      driver: StreamDriver;
      sync: BlockSync;
      transport: ReplayTransport | WsTransport | LabTransport;
      /** The scene draws an accepted baseline of the current epoch. */
      readonly ready: boolean;
      bench?: unknown;
    };
  }
}

/** A banner for loading, error and stale states, shown even with the HUD off. */
function statusBanner(): (text: string | undefined, level: "info" | "error") => void {
  const el = document.createElement("div");
  el.id = "scene-status";
  el.style.cssText = "position:fixed;left:50%;top:12px;transform:translateX(-50%);z-index:20;max-width:80vw;padding:6px 12px;border-radius:6px;font:13px/1.4 ui-monospace,monospace;white-space:pre-wrap;pointer-events:none";
  document.body.append(el);
  return (text, level) => {
    el.hidden = text === undefined;
    el.textContent = text ?? "";
    if (text === undefined) return;
    el.style.background = level === "error" ? "#fde8e6ee" : "#ffffffcc";
    el.style.color = level === "error" ? "#8a1408" : "#223";
  };
}

async function main(): Promise<void> {
  // The schema compile of the first parse (about 40 ms) and the renderer's creation each get a
  // task of their own, apart from module evaluation.
  const nextTask = () => new Promise((resolve) => setTimeout(resolve, 0));
  await nextTask();
  const canvas = document.querySelector<HTMLCanvasElement>("#scene")!;
  const banner = statusBanner();
  banner(experiment ? "Starting World Lab…" : live ? `live ${LIVE_WORLD}: connecting to the runtime` : `replay ${replayName}: loading`, "info");
  let start: LabStart | undefined;
  if (import.meta.env.DEV && experiment) {
    try {
      start = await loadLabStart(history.state?.recording);
    } catch (error) {
      banner(`World Lab: ${(error as Error).message}`, "error");
      const retry = document.createElement("button");
      retry.textContent = "Reconnect";
      retry.style.cssText = "position:fixed;left:12px;top:12px;padding:7px 12px";
      retry.onclick = () => { history.replaceState(null, ""); location.reload(); };
      document.body.append(retry);
      return;
    }
  }
  const world = start?.manifest ?? parse("WorldManifest", islandManifest);
  await nextTask();
  const dpr = params.get("dpr");
  const scene = new IslandScene({
    canvas, manifest: world,
    assetBase: base,
    quality: (params.get("quality") as Quality | null) ?? "high",
    ...(dpr ? { pixelRatio: Number(dpr) } : {}),
  });
  await scene.init(world, start?.assetManifest, params.get("inspection") !== "0");

  // ---- stream and block source
  let driver: StreamDriver;
  let sync: BlockSync;
  let transport: ReplayTransport | WsTransport | LabTransport;
  let lab: LabTransport | undefined;
  let replay: ReplayTransport | undefined;
  let restoredView: CameraView | undefined;
  let restoredComparison: unknown;
  if (live) {
    // Same origin: the deployed page's own API, or the dev server's /v1 proxy to the runtime.
    const session = liveSession({
      worldId: LIVE_WORLD,
      client: new ObserverClient(location.origin),
      rules: world.blocks,
      origin: location.origin,
    });
    ({ driver, sync, transport } = session);
  } else if (import.meta.env.DEV && start) {
    const session = labSession(start);
    ({ driver, sync, transport } = session);
    lab = session.transport;
    const saved = resumeLab(start, history.state?.lab);
    if (saved) {
      lab.speed = saved.speed;
      lab.seek(saved.tick);
      lab.probe(saved.support);
      lab.playing = saved.playing;
      restoredComparison = history.state?.comparison;
      const view = history.state?.camera;
      if (Array.isArray(view?.target) && view.target.length === 3 && typeof view.perspective === "boolean" &&
          [view.height, view.pitch, view.yaw, ...view.target].every(Number.isFinite) && view.height > 0) restoredView = view;
    }
    history.replaceState(null, "");
  } else {
    const recorded = await fetchRecordedWorld(`${base}${RECORDED_WORLD_PATH}`);
    const session = replaySession({
      stream: replayName,
      world: recorded,
      rules: world.blocks,
      seekSeconds: Number(params.get("seek") ?? "0"),
      rate: Number(params.get("rate") ?? "1"),
    });
    ({ driver, sync, transport } = session);
    replay = session.transport;
  }
  scene.attach(driver, sync);
  if (transport instanceof WsTransport) transport.start();

  // ---- camera
  const requested = params.get("view");
  const initialView = requested ?? "island";
  const view = start ? sampleView(start) : Object.hasOwn(BOOKMARKS, initialView) ? BOOKMARKS[initialView]! : BOOKMARKS.island!;
  scene.rig.go(restoredView ?? view, true);
  const follow = (id: string) => {
    scene.rig.follow = {
      id,
      get: () => {
        const o = scene.entities.object(id);
        return o ? [o.position.x, o.position.y, o.position.z] : undefined;
      },
    };
  };
  const followCreature = () => follow(CREATURE);
  /** The selected animal, or the creature. */
  const followSelected = () => follow(scene.selected !== undefined && scene.entities.animal(scene.selected) ? scene.selected : CREATURE);
  if (!lab && (params.get("follow") === "1" || params.get("view") === "creature")) followCreature();
  if (params.get("cinematic") === "1") {
    scene.rig.cinematic = true;
    if (!lab) followCreature();
  }

  // ---- HUD and controls
  const hud = new Hud(document.body, !!lab);
  hud.visible = params.get("hud") !== "0" && params.get("cinematic") !== "1";
  const select = document.createElement("select");
  select.setAttribute("aria-label", "Data source");
  for (const n of ["live", ...(labEnabled || lab ? ["lab"] : []), ...REPLAY_STREAMS]) {
    const o = document.createElement("option");
    o.value = n;
    o.textContent = n === "lab" ? "World Lab" : n === "live" ? "Live island" : `Replay · ${n}`;
    o.selected = n === streamName;
    select.append(o);
  }
  const switchSource = (source: string) => {
    if (source === "live") params.delete("stream");
    else params.set("stream", source);
    params.delete("seek");
    if (source === "lab") {
      params.delete("view");
      params.delete("follow");
    }
    location.search = params.toString();
  };
  select.onchange = () => switchSource(select.value);
  hud.addControl(select, true);
  if (labEnabled && !lab) hud.addButtons({ "World Lab": { onClick: () => switchSource("lab") } });
  let updateLabControls: (() => void) | undefined;
  const saveLab = (tick?: number) => {
    history.replaceState({
      lab: lab!.resumeState(tick),
      ...(start?.runs ? { recording: start.runDigest, camera: scene.rig.goal, comparison: comparison?.preferences() } : {}),
    }, "");
  };
  let comparison: ReturnType<typeof mountComparison> | undefined;
  let switchStarted: number | undefined;
  let founders = new Set(start?.blocks.plants.map(p => p.ownerId));
  if (lab) {
    let run = lab;
    const toggle = document.createElement("button");
    const step = document.createElement("button");
    step.textContent = "Step";
    step.title = "Advance one simulation tick";
    const speed = document.createElement("select");
    speed.setAttribute("aria-label", "Simulation speed");
    for (const rate of [1, 60, 600, 1800, 7200]) {
      speed.add(new Option(`${rate}×`, String(rate), false, rate === run.speed));
    }
    speed.onchange = () => { run.speed = Number(speed.value); };
    const seekForm = document.createElement("form");
    const target = document.createElement("input");
    target.type = "number";
    target.min = "0";
    target.max = String(Math.min(run.end, Math.floor(Number.MAX_SAFE_INTEGER / world.clock.stepMillis)));
    target.step = "1";
    target.required = true;
    target.placeholder = "Go to tick";
    target.setAttribute("aria-label", "Target tick");
    const seek = document.createElement("button");
    seek.type = "submit"; seek.textContent = "Go";
    seekForm.append(target, seek);
    const reconnect = (tick?: number) => {
      saveLab(tick);
      location.reload();
    };
    seekForm.onsubmit = event => {
      event.preventDefault();
      const tick = target.valueAsNumber;
      if (!validate("Tick", tick).ok) return;
      run.pause();
      // A rewind requires a fresh Go state, including when an advance is already in flight.
      if (tick < run.requestedTick && !start?.runDigest) reconnect(tick);
      else run.seek(tick);
      target.blur();
      refresh();
    };
    const layer = document.createElement("button");
    layer.textContent = "Other layer";
    layer.title = "Inspect the next supporting surface in this column";
    const nextLayer = () => {
      const p = scene.fieldFrame?.probe;
      return p?.status === "ok" ? scene.ground?.nextLayer(p.sample.support) : undefined;
    };
    layer.onclick = () => { const other = nextLayer(); if (other) run.probe(other); };
    const reconnectButton = document.createElement("button");
    reconnectButton.textContent = "Reconnect";
    reconnectButton.onclick = () => reconnect();
    const charts = document.createElement("section");
    if (import.meta.env.DEV && labEnabled && start?.runs && start.capabilities?.includes("history")) {
      const { mountComparison } = await import("./comparison-panel.ts");
      comparison = mountComparison(hud.root, scene, { start, driver, sync, transport: run }, session => {
        ({ start, driver, sync, transport } = session);
        run = lab = session.transport;
        founders = new Set(start.blocks.plants.map(p => p.ownerId));
        target.max = String(run.end);
        switchStarted = performance.now();
      }, restoredComparison);
    } else if (import.meta.env.DEV && start && hasVegetationSamples(start)) {
      const panel = document.createElement("details");
      panel.className = "card ecology";
      panel.open = !matchMedia("(max-width: 760px)").matches;
      const title = document.createElement("summary");
      title.textContent = "Population history";
      panel.append(title,charts);
      hud.root.append(panel);
      void loadCharts(charts,start,tick => { if (!run.error) run.seek(tick); })
        .then(dispose => addEventListener("pagehide",dispose,{once:true}))
        .catch((e: Error) => { charts.textContent = e.message; });
    }
    const refresh = () => {
      const tick = scene.fieldFrame?.tick;
      if (tick !== undefined && charts.dataset.tick !== String(tick)) {
        charts.dataset.tick = String(tick);
        charts.dispatchEvent(new Event("sample"));
      }
      charts.inert = !!run.error;

      toggle.textContent = run.playing || run.destination !== undefined ? "Pause" : "Play";
      toggle.disabled = !scene.ready || !!run.error;
      step.disabled = tick === run.end || toggle.disabled || run.playing || run.destination !== undefined || run.busy;
      target.disabled = seek.disabled = toggle.disabled;
      layer.hidden = !nextLayer();
      speed.disabled = !!run.error;
    };
    if (comparison) {
      toggle.title = "Play or pause (Space)";
      step.title += " (.)";
      addEventListener("keydown", event => {
        if (event.repeat || event.ctrlKey || event.altKey || event.metaKey ||
            (event.target instanceof HTMLElement && event.target.closest("input,select,button,summary,[contenteditable]"))) return;
        if (event.key === " ") { event.preventDefault(); toggle.click(); }
        if (event.key === ".") step.click();
      });
    }
    toggle.onclick = () => {
      if (run.playing || run.destination !== undefined) run.pause(); else run.playing = true;
      refresh();
    };
    step.onclick = () => { run.step(); refresh(); };
    updateLabControls = refresh;
    refresh();
    for (const el of [toggle, step, speed, seekForm, layer]) hud.addControl(el);
    hud.addControl(reconnectButton, true);
  }
  let dropped = false;
  // A simulated drop is a replay control; the live page has no socket to drop.
  if (replay !== undefined) {
    const r = replay;
    hud.addButtons({
      "drop connection": {
        onClick: () => {
          const now = performance.now();
          if (!dropped) {
            r.disconnect(now);
            driver.disconnected("socket closed (simulated)");
          } else r.reconnect(now, driver.resumeParams(), true);
          dropped = !dropped;
        },
        active: () => dropped,
      },
    }, true);
  }
  if (!lab) hud.addButtons({
    follow: {
      onClick: () => (scene.rig.follow ? (scene.rig.follow = undefined) : followSelected()),
      active: () => !!scene.rig.follow,
    },
    perspective: { onClick: () => scene.rig.togglePerspective(), active: () => scene.rig.goal.perspective },
    cinematic: {
      onClick: () => {
        scene.rig.cinematic = !scene.rig.cinematic;
        if (scene.rig.cinematic && !lab) followCreature();
      },
      active: () => scene.rig.cinematic,
    },
    fullscreen: { onClick: () => void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen()) },
  }, true);
  const views = document.createElement("select");
  views.setAttribute("aria-label", "Camera position");
  if (!lab) for (const name of Object.keys(BOOKMARKS)) {
    views.add(new Option(`View · ${name}`, name, false, BOOKMARKS[name] === view));
  }
  const go = (name: string) => {
    // A lab has its own ground, so only its creature has a place there.
    if (!Object.hasOwn(BOOKMARKS, name) || (lab && !(name === "creature" && scene.entities.object(CREATURE)))) return;
    scene.rig.follow = undefined;
    scene.rig.go(BOOKMARKS[name]!);
    if (name === "creature") followCreature();
    views.value = name;
  };
  views.onchange = () => go(views.value);
  if (!lab) hud.addControl(views);
  // Only a live world has a mind to show.
  const observer = new ObserverClient(location.origin);
  const mind = live ? new MindCard(hud.root, world.clock, () => observer.creaturePanel(LIVE_WORLD, CREATURE)) : undefined;
  if (mind) hud.addButtons({ Mind: { onClick: () => mind.toggle(), active: () => mind.open } });
  hud.addButtons({ Tools: { onClick: () => hud.toggleTools(), active: () => hud.toolsOpen } });

  bindCameraInput(canvas, scene.rig, (x, y) => {
    if (lab) {
      const bed = scene.pickSupport(x, y);
      if (bed) lab.probe(bed);
    } else scene.selected = scene.pick(x, y);
  });
  addEventListener("keydown", (e) => {
    if (e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement || e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === "Tab" && (comparison || e.target instanceof HTMLButtonElement || e.shiftKey)) return;
    const k = e.key.toLowerCase();
    if (k === "q") scene.rig.rotate(Math.PI / 4);
    else if (k === "e") scene.rig.rotate(-Math.PI / 4);
    else if (k === "f") scene.rig.follow ? (scene.rig.follow = undefined) : followSelected();
    else if (k === "p") scene.rig.togglePerspective();
    else if (k === "h") hud.visible = !hud.visible;
    else if (k === "m") mind?.toggle();
    else if (k === "g") void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen());
    else if (k === "tab") {
      e.preventDefault();
      scene.rig.cinematic = !scene.rig.cinematic;
      hud.visible = !scene.rig.cinematic;
      if (scene.rig.cinematic && !lab) followCreature();
    } else if (/^[1-9]$/.test(k)) {
      const name = Object.keys(BOOKMARKS)[Number(k) - 1]!;
      // A comparison shows at most two runs.
      if (comparison && Number(k) <= 2) comparison.switchTo(Number(k) - 1);
      else go(name);
    } else if (k === "w" || k === "arrowup") scene.rig.pan(0, 0.05);
    else if (k === "s" || k === "arrowdown") scene.rig.pan(0, -0.05);
    else if (k === "a" || k === "arrowleft") scene.rig.pan(-0.05, 0);
    else if (k === "d" || k === "arrowright") scene.rig.pan(0.05, 0);
    hud.refreshButtons();
  });
  addEventListener("resize", () => scene.resize());

  // ---- status: loading, error and stale states (never a stand-in island)
  const describe = (): [string | undefined, "info" | "error"] => {
    const mode = lab ? "World Lab" : live ? `live ${LIVE_WORLD}` : `replay ${replayName}`;
    if (lab?.error) return [lab.error, "error"];
    if (scene.error !== undefined) return [`${mode}: ${scene.error}`, "error"];
    const info = driver.info;
    if (info.phase === "fatal") return [`${mode}: stream stopped: ${info.detail}`, "error"];
    if (live && (info.phase === "disconnected" || info.phase === "stale")) {
      const what = scene.ready ? "stale, showing the last verified world" : "runtime unreachable";
      const w = transport instanceof WsTransport ? transport.status : undefined;
      return [`${mode}: ${what}: ${info.detail}${w?.state === "reconnecting" ? ` (${w.detail})` : ""}`, "error"];
    }
    const b = sync.status;
    if (b.state === "fatal" || b.state === "stale") return [`${mode}: blocks ${b.state}: ${b.detail}`, "error"];
    if (!scene.ready) return [`${mode}: ${b.state === "loading" || b.state === "resyncing" ? `blocks ${b.state}` : "building the world"}${b.detail ? `: ${b.detail}` : ""}`, "info"];
    return [undefined, "info"];
  };

  // ---- loop
  let framedSample = !!restoredView;
  let hudFrame: LabFrame | undefined;
  let hudTimer = 0;
  let statusTimer = 0;
  const loop = (now: number) => {
    for (const m of transport.pump(now)) driver.receive(m, now);
    if (lab) {
      const state = sync.status.state;
      if (driver.info.phase === "fatal" || state === "fatal" || state === "stale" || state === "resyncing" || scene.error) {
        lab.stop(scene.error ?? (driver.info.phase === "fatal" ? driver.info.detail : sync.status.detail));
      }
      // Keep the canvas, HUD and active run label together during a hot switch.
      // Slow loads fall back to the normal progressive viewer. Errors and seeks
      // always take precedence over completing the switch.
      if (switchStarted !== undefined && now - switchStarted < 1000 && !lab.error && lab.frame &&
          lab.destination === undefined && !scene.prepareLabSwitch(lab)) {
        requestAnimationFrame(loop);
        return;
      }
      switchStarted = undefined;
      if (comparison) comparison.update(now);
      else scene.showFields(lab.probing ? scene.fieldFrame : lab.frame);
      if (!framedSample && start && scene.fieldFrame) {
        const { probe, tiles } = scene.fieldFrame;
        scene.rig.go(sampleView(start, tiles, probe.status === "ok" ? probe.sample.support : probe.support), true);
        framedSample = true;
      }
      lab.advance(now, scene.ready && state === "live" && !document.hidden &&
        (scene.fieldFrame === lab.frame || lab.probing));
    }
    scene.frame(now, lab ? (!lab.error && (lab.playing || !!lab.destination) ? "playing" : "paused") : undefined);
    if (now - statusTimer > 250 || (lab && scene.fieldFrame !== hudFrame)) {
      statusTimer = now;
      banner(...describe());
    }
    if (hud.visible && (now - hudTimer > 250 || scene.fieldFrame !== hudFrame)) {
      hudFrame = scene.fieldFrame;
      hudTimer = now;
      const store = driver.store;
      updateLabControls?.();
      hud.update({
        info: driver.info,
        tick: store.tick,
        timeOfDay: store.environment?.timeOfDay ?? scene.timeOfDay,
        labState: lab ? (lab.error ? "stopped" : lab.playing || !!lab.destination ? "running" : "paused") : undefined,
        ...(start ? {
          experiment: start.experiment, founders,
          ...(scene.fieldFrame ? { sample: scene.fieldFrame } : {}),
          plantStock: (id: string) => sync.store?.plant(id)?.products.map(p => p.itemType+" · "+p.fill).join(", "),
          plantLabel: (id: string) => {
            const plant = store.entities.get(id);
            return plant?.label ?? plant?.assetId.split(".").at(-1)?.replaceAll("_", " ");
          },
        } : {}),
        calendar: store.environment?.region ? calendarLabel(store.simMillis, world.clock, world.climate.yearLengthDays) : undefined,
        environment: store.environment,
        water: sync.store?.water,
        creature: store.entities.get(CREATURE),
        events: store.recentEvents,
        metrics: scene.metrics.snapshot(scene.renderer),
        clip: scene.entities.creature(CREATURE)?.current,
        warnings: [...scene.lib.warnings, ...scene.entities.warnings],
        workshop: world.workshop,
        selected: scene.selected ? store.entities.get(scene.selected) : undefined,
        streamName,
      });
      hud.refreshButtons();
    }
    requestAnimationFrame(loop);
  };
  window.symbios = {
    mode: lab ? "lab" : live ? "live" : "replay",
    scene,
    get driver() { return driver; },
    get sync() { return sync; },
    get transport() { return transport; },
    get ready() {
      return scene.ready;
    },
  };
  if (lab) {
    addEventListener("pagehide", event => {
      if (event.persisted) saveLab();
      comparison?.dispose();
      lab!.stop("Page closed");
      scene.showFields(undefined);
      scene.dispose();
    }, { once: true });
    addEventListener("pageshow", event => { if (event.persisted) location.reload(); });
  }
  requestAnimationFrame(loop);
}

main().catch((e: unknown) => {
  const detail = document.createElement("pre");
  detail.style.cssText = "position:fixed;top:8px;left:8px;color:#a00;background:#fff8;padding:8px";
  detail.textContent = String((e as Error).stack ?? e);
  document.body.append(detail);
  throw e;
});
