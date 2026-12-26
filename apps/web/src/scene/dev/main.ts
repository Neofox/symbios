/// <reference types="vite/client" />
import { parse, validate, type CreaturePanel, type EntityDelta, type LabFrame, type LabStart } from "@symbios/contracts";
import { Vector3 } from "three";
import islandManifest from "../../../../../worlds/island/manifest.json" with { type: "json" };
import { ObserverClient } from "../../observer.ts";
import type { BlockSync } from "../blocks/sync.ts";
import { fetchRecordedWorld, RECORDED_WORLD_PATH, REPLAY_STREAMS } from "../fixtures/recorded-blocks.ts";
import { BOOKMARKS, type CameraView } from "../render/camera.ts";
import { IslandScene, type Quality } from "../render/island-scene.ts";
import type { StreamDriver } from "../stream/driver.ts";
import type { ReplayTransport } from "../stream/replay.ts";
import { liveSession, WsTransport } from "../stream/ws.ts";
import { labSession, LabTransport } from "../stream/lab.ts";
import { loadLabStart, resumeLab } from "../stream/field-session.ts";
import { sampleView } from "../render/field-overlay.ts";
import type { mountComparison } from "./comparison-panel.ts";
import { Hud, type Control } from "./hud.ts";
import { surfaceBlocks, waterBodyBlocks, type Surface } from "./surface.ts";
import { sceneryBlocks } from "./scenery.ts";
import { AwayCard, spanWords } from "./away-card.ts";
import { type Goal, newsLines, Visits } from "./away.ts";
import { MindCard, nameOf, watchMind } from "./mind-panel.ts";
import { hasVegetationSamples, loadCharts } from "./vegetation-charts.ts";
import { calendarLabel, seasonLabel } from "./readings.ts";
import { bindCameraInput } from "./input.ts";
import { Calls } from "./dog-voice.ts";
import { type Burning, type Called, crackling, Flute, hearing } from "./flute.ts";
import { cluckAt, clucking } from "./hen-voice.ts";
import { LetterCard, Mailbox } from "./letters.ts";
import { WorkView } from "./work-view.ts";
import { PHONE } from "./ui.ts";
import { Voice } from "./voice.ts";
import { pretendSky } from "./pretend-sky.ts";
import type { AmbienceFrame } from "./ambience.ts";
import { waterside } from "./waterside.ts";
import { WeatherSound } from "./weather-sound.ts";
import { beach, pretendBoat } from "./pretend-boat.ts";
import { pretendBeacon } from "./pretend-beacon.ts";
import { pretendDog } from "./pretend-dog.ts";
import { Songbook } from "./songbook.ts";
import "./ui.css";
import "./songbook.css";

/**
 * 0B harness. By default it observes the live runtime for wld_island over its WebSocket stream (hello,
 * snapshot, deltas, events and heartbeats), with event pages and the verified `/blocks` download
 * over HTTP, all through the same-origin `/v1` API. With `stream=lab` it drives a private
 * World Lab experiment through the lab dev server. Other streams replay a recording with the runtime
 * stopped: the synthetic day stream or a contract fixture, with the committed block export as the
 * recording's block download. URL parameters (all optional):
 *   stream=lab|day|island-walk|revision-gap|epoch-change|dig-a-hole|build-a-wall|breach-the-lake   view=island|home|creature|cottage|pond|garden|hive|breach
 *   seek=<sim seconds into the day stream>  rate=<replay speed>  quality=high|balanced|low
 *   dpr=<fixed pixel ratio>  hud=0  follow=1  cinematic=1  bench=<seconds>
 *   inspection=0 (Lab only, hide field markers and use normal lighting)
 *   mind=demo|<state> (dev server only, a made-up mind to look at the interface with: mind-demo.ts)
 *   sky=thunder,fog,rainbow,shooting_stars,northern_lights|none (dev server only, a made-up sky: pretend-sky.ts)
 *   boat=landed|visit (dev server only, a boat on the west coast: pretend-boat.ts)
 *   beacon=ruin|base|tower|room|lit|build (dev server only, a made-up lighthouse and hens: pretend-beacon.ts)
 *   dog=play|poses|finds|moods|fire|run|walk|door  spot=<x>,<z>  dogfrom=<seconds> (dev server only, a made-up dog: pretend-dog.ts)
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
/** The heights that its words float over: just above its hat, and lower when it lies down. */
const HAT_METERS = 2.1;
const LYING_METERS = 1;
/** Whether to restore sound on the next visit, after a gesture. */
const SOUND = "symbios.sound";
/** Whether a house opens for whoever is in it, as this browser remembers it. */
const INSIDE = "symbios.inside";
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
  document.body.append(el);
  return (text, level) => {
    el.hidden = text === undefined;
    el.textContent = text ?? "";
    el.className = level;
  };
}

/** The cards are pale by day and dark by night, like the island behind them. In between they stay as they are. */
function dressFor(daylight: number | undefined): void {
  if (daylight === undefined || (daylight > 0.08 && daylight < 0.12)) return;
  document.documentElement.dataset.light = daylight < 0.1 ? "night" : "day";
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
      retry.className = "retry";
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
  scene.pretend = import.meta.env.DEV ? pretendSky(params.get("sky")) : undefined;
  await scene.init(world, start?.assetManifest, params.get("inspection") !== "0");

  // ---- stream and block source
  let driver: StreamDriver;
  let sync: BlockSync;
  let transport: ReplayTransport | WsTransport | LabTransport;
  let lab: LabTransport | undefined;
  let replay: ReplayTransport | undefined;
  const replayRate = Number(params.get("rate") ?? "1");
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
    const [recorded, { replaySession }] = await Promise.all([
      fetchRecordedWorld(`${base}${RECORDED_WORLD_PATH}`),
      import("../fixtures/replay-session.ts"),
    ]);
    const session = replaySession({
      stream: replayName,
      world: recorded,
      rules: world.blocks,
      seekSeconds: Number(params.get("seek") ?? "0"),
      rate: replayRate,
    });
    ({ driver, sync, transport } = session);
    replay = session.transport;
  }
  scene.attach(driver, sync);
  if (transport instanceof WsTransport) transport.start();
  const [spotX = -4, spotZ = 2, spotY = 60] = (params.get("spot") ?? "").split(",").filter(Boolean).map(Number);
  const madeUpDog = import.meta.env.DEV && !live ? pretendDog(params.get("dog"), [spotX, spotZ], Number(params.get("dogfrom") ?? "0")) : undefined;
  const madeUpBoat = import.meta.env.DEV && replay ? pretendBoat(params.get("boat"), world.finds?.trade) : undefined;
  const madeUpBeacon = import.meta.env.DEV && !live ? pretendBeacon(params.get("beacon"), params.has("spot") ? [spotX, spotZ] : [-16.5, 11], world.restorations?.[0]) : undefined;
  const { origin: corner, blockMeters: block } = world.blocks.volume;
  const place = {
    floor: (x: number, z: number) => scene.ground?.supportBelow(x, spotY + 0.6, z)?.topY ?? 0,
    anchor: ({ x, y, z }: { x: number; y: number; z: number }) => ({ x: Math.round((x - corner.x) / block) - 1, y: Math.round((y - corner.y) / block), z: Math.round((z - corner.z) / block) - 1 }),
  };

  // ---- camera
  const requested = params.get("view");
  const initialView = requested ?? "island";
  const view = start ? sampleView(start) : madeUpBoat && !requested ? beach : Object.hasOwn(BOOKMARKS, initialView) ? BOOKMARKS[initialView]! : BOOKMARKS.island!;
  scene.rig.go(restoredView ?? view, true);
  const seen = new Vector3();
  const follow = (id: string) => {
    scene.rig.follow = { id, get: () => scene.entities.seenAt(id, seen)?.toArray() };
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
  if (lab) await import("./lab.css");
  let surface: Surface | undefined;
  let hudTimer = 0;
  const unpick = () => {
    surface = undefined;
    scene.selected = undefined;
    hudTimer = -Infinity;
  };
  const hud = new Hud(document.body, !!lab, unpick);
  hud.visible = params.get("hud") !== "0" && params.get("cinematic") !== "1";
  const select = document.createElement("select");
  select.setAttribute("aria-label", "Data source");
  for (const n of ["live", ...(labEnabled || lab ? ["lab"] : []), ...REPLAY_STREAMS]) {
    const o = document.createElement("option");
    o.value = n;
    o.textContent = n === "lab" ? "World Lab" : n === "live" ? "Live island" : `Recording: ${n.replaceAll("-", " ")}`;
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
  if (labEnabled && !lab) hud.addButton({ label: "World Lab", onClick: () => switchSource("lab") });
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
    hud.addButton({
      label: "Drop connection",
      onClick: () => {
        const now = performance.now();
        if (!dropped) {
          r.disconnect(now);
          driver.disconnected("socket closed (simulated)");
        } else r.reconnect(now, driver.resumeParams(), true);
        dropped = !dropped;
      },
      active: () => dropped,
    }, true);
  }
  // Keep the boat reachable on touch devices even when it lands out of sight.
  const boat = () => {
    if (world.finds?.trade) for (const entity of driver.store.entities.values()) if (entity.trade) return entity;
    return undefined;
  };
  const lookUp = () => scene.rig.lookUp(scene.phenomena.toward);
  const go = (name: string) => {
    // A lab has its own ground, so only its creature has a place there.
    if (!Object.hasOwn(BOOKMARKS, name) || (lab && !(name === "creature" && scene.entities.object(CREATURE)))) return;
    scene.rig.follow = undefined;
    scene.rig.go(BOOKMARKS[name]!);
    if (name === "creature") followCreature();
    unpick();
  };
  const toggleFollow = () => (scene.rig.follow ? (scene.rig.follow = undefined) : followSelected());
  const toggleCinematic = () => {
    scene.rig.cinematic = !scene.rig.cinematic;
    if (scene.rig.cinematic && !lab) followCreature();
  };
  const toggleFullscreen = () => void (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen());
  if (!lab) {
    hud.addButton({ label: "Island", hint: "Zoom out to the whole island (1)", onClick: () => go("island") }, true);
    hud.addButton({ label: "Sky", hint: "Look up or down (U)", onClick: lookUp }, true);
    hud.addButton({ label: "Visit boat", there: () => !!boat(), onClick: () => {
      const vessel = boat();
      if (vessel) lookAt(vessel.id);
    } }, true);
    hud.addButton({ label: "Follow", picture: "follow", hint: "Keep the camera on the creature, or on the animal you clicked (F)", onClick: toggleFollow, active: () => !!scene.rig.follow });
    hud.addButton({ label: "Perspective", hint: "Off, the island is drawn like a map (P)", onClick: () => scene.rig.togglePerspective(), active: () => scene.rig.goal.perspective }, true);
    hud.addButton({ label: "Cinematic", hint: "The camera drifts slowly around the creature (Tab, which also hides the cards)", onClick: toggleCinematic, active: () => scene.rig.cinematic }, true);
    hud.addButton({ label: "Full screen", hint: "G", onClick: toggleFullscreen, active: () => !!document.fullscreenElement }, true);
    const help = document.createElement("details");
    help.innerHTML = `<summary>Keys and mouse</summary><dl>${[
      ["Click or tap", "Inspect the island"], ["F", "Follow the creature or selected animal"], ["M", "Its mind"], ...(live ? [["L", "Letters"], ["B", "Songbook"]] : []), ["R", "Its last words again"], ["1 to 9", "Camera shortcuts"], ["W A S D", "Move"], ["Q E", "Turn"], ["U", "Look up at the sky, and down again"], ["P", "Perspective or map"],
      ["Tab", "Cinematic"], ["G", "Full screen"], ["H", "Hide or show the cards"], ["Esc", "Close what you clicked"], ["Drag", "Move, or turn with the right button"], ["Wheel", "Nearer or farther"],
    ].map(([k, v]) => `<div><dt>${v}</dt><dd>${k}</dd></div>`).join("")}</dl>`;
    hud.addNote(help);
  }

  scene.looksInside = localStorage.getItem(INSIDE) !== "off";
  hud.addButton({ label: "Look inside", hint: "Opens the house that the creature is in, so that you see it there", active: () => scene.looksInside, onClick: () => {
    scene.looksInside = !scene.looksInside;
    localStorage.setItem(INSIDE, scene.looksInside ? "on" : "off");
  } }, true);

  // ---- the creature's mind and voice. Only a live world has one, or the dev server's made-up one.
  let heard: CreaturePanel | undefined;
  let mind: MindCard | undefined;
  let voice: Voice | undefined;
  let again: (() => void) | undefined;
  let letters: LetterCard | undefined;
  let songbook: Songbook | undefined;
  let away: AwayCard | undefined;
  let visits: Visits | undefined;
  // Only one sheet fits beside the dock on a phone. Closing Letters keeps the draft.
  const showCard = (which: "mind" | "letters" | "tools" | "away" | "inspection") => {
    const phone = matchMedia(PHONE).matches;
    if (which === "mind" && !phone) return;
    unpick();
    if (phone) {
      hud.collapseOverview();
      if (which !== "mind" && mind?.open) mind.open = false;
    }
    if (which !== "letters" && letters?.open) letters.open = false;
    if (which !== "away" && away?.open) away.open = false;
    if (which !== "tools" && hud.toolsOpen) hud.toggleTools();
  };
  /** What the page calls it in the middle of a sentence. */
  const itsName = () => heard?.panel?.name ?? "the creature";
  const madeUp = import.meta.env.DEV ? params.get("mind") : null;
  if (live || (madeUp && !lab)) {
    const observer = new ObserverClient(location.origin);
    const read = import.meta.env.DEV && madeUp
      ? (await import("./mind-demo.ts")).demoMind(madeUp)
      : () => observer.creaturePanel(LIVE_WORLD, CREATURE);
    const words = voice = new Voice(document.body);
    // Its words keep clear of the cards, and so does what the camera looks at.
    const clear = () => {
      const { left, top, right, bottom } = words.free = hud.free(mind?.el, ...[letters?.el, away?.el].filter((el) => el !== undefined));
      // On a phone it stands lower, so that there is room for its words above it.
      const down = matchMedia(PHONE).matches ? 0.7 : 0.5;
      scene.rig.offset = { x: (left + right) / 2 / innerWidth - 0.5, y: (top + (bottom - top) * down) / innerHeight - 0.5 };
    };
    again = () => {
      // Its words float over its head, so the camera goes to it first.
      if (!words.near) go("creature");
      words.again();
    };
    const card = mind = new MindCard(hud.root, world.clock, { again, changed: () => {
      if (mind?.open) showCard("mind");
      clear();
    } });
    hud.addButton({ label: "Mind", picture: "mind", hint: "What it thinks and knows (M)", onClick: () => card.toggle(), active: () => card.open });
    // Only a world that lives now has somebody who reads a letter.
    if (live) {
      const box = new Mailbox(observer, LIVE_WORLD, localStorage, () => {
        scene.entities.letterWaits = box.waiting;
        letters?.update();
      });
      const shown = letters = new LetterCard(box, world.clock, () => {
        if (shown.open) showCard("letters");
        clear();
        hud.refreshButtons();
      }, id => songbook?.show(id));
      hud.addCard(shown.el);
      hud.addButton({ label: "Letters", picture: "letter", phone: "picture", hint: "Write to it, and read what it writes (L)", onClick: () => { shown.open = !shown.open; }, active: () => shown.open,
        news: () => ({ count: box.unopened, what: `new from ${itsName()}` }) });
      driver.addListener({
        event: (e) => box.hear(e),
        eventBaseline: (_, reason) => { if (reason !== "start") void box.load(reason === "reset"); },
      });
      void box.load();

      const lead = (goal: Goal) => {
        if (goal.to === "song") return songbook?.show(goal.id);
        if (goal.to === "letters") {
          shown.open = true;
          return;
        }
        if (goal.to === "story") card.turnTo("Story");
        else lookAt(goal.id);
        // On a phone it covers what it leads to.
        if (matchMedia(PHONE).matches) news.open = false;
      };
      const news = away = new AwayCard({ go: lead, changed: () => {
        if (away?.open) showCard("away");
        clear();
        hud.refreshButtons();
      } });
      hud.addNews(news.el);
      visits = new Visits(LIVE_WORLD, world.clock.stepMillis, {
        store: localStorage,
        page: (after, limit) => observer.eventPage(LIVE_WORLD, after, limit),
        tell: async (visit, gone, since, first) => {
          if (box.state !== "ready") throw new Error("the letters are not there yet");
          const lines = newsLines({
            since, now: driver.store.tick, creatureId: CREATURE, panel: await read(), letters: box.letters, unopened: box.unopened, visitor: box.visitor,
            things: driver.store.entities, finds: world.finds, restorations: world.restorations, clock: world.clock,
          });
          if (lines.length) news.prepare(spanWords(visit, gone, since, Date.now(), world.clock), lines, first);
        },
      });
    }
    hud.onResize(clear, card.el, ...[letters?.el, away?.el].filter((el) => el !== undefined));
    watchMind(read, (p) => {
      if (!(p instanceof Error)) words.hear(heard = p);
      card.show(p);
      if (letters && heard) letters.name = nameOf(heard);
    });
  }
  hud.addButton({ label: "Tools", picture: "tools", hint: "Camera, recordings, keys and all the numbers", onClick: () => {
    hud.toggleTools();
    if (hud.toolsOpen) showCard("tools");
  }, active: () => hud.toolsOpen });
  if (away) {
    const card = away;
    const button: Control = { label: "While you were away", hint: "What happened while you were away", there: () => card.tells, active: () => card.seen, onClick: () => {
      card.open = !card.seen;
    } };
    hud.addButton({ ...button, picture: "away", small: true });
  }

  // ---- The air, water and weather follow the view. Timed performances belong to the live stream.
  const calls = new Calls();
  const flute = live || replay ? new Flute(false) : undefined;
  /** What calls now, near enough to be heard: a dog, or else where somebody builds, or else the nearest hen. */
  const calling = (): Called | undefined => {
    const seconds = scene.interp.renderTime / 1000;
    const call = calls.next(scene.entities.deeds, seconds), from = call && scene.hear(call.animalId);
    if (from && hearing(from.distance) > 0) return { ...call, ...from };
    const built = scene.entities.brought.at(-1), site = built && scene.hear(built.entityId);
    if (site && hearing(site.distance) > 0) return { ...built, ...site, kind: "blocks" };
    let near: Called | undefined;
    for (const id of scene.entities.hens()) {
      const says = cluckAt(id, seconds), there = says && scene.hear(id);
      if (there && clucking(there.distance) > (near ? clucking(near.distance) : 0)) near = { ...says, ...there, kind: "cluck" };
    }
    return near;
  };
  const weather = flute && new WeatherSound(flute.device);
  let ambience: AmbienceFrame | undefined, listenAt = 0;
  if (flute) {
    // Remember the preference, but show the speaker as off until a gesture actually opens the device.
    let restore = localStorage.getItem(SOUND) === "on";
    const toggleSound = () => {
      restore = false;
      flute.on = !flute.on;
      localStorage.setItem(SOUND, flute.device.enabled ? "on" : "off");
      hud.refreshButtons();
    };
    if (live) {
      const book = songbook = new Songbook(document.body, LIVE_WORLD, world.clock, flute, toggleSound);
      hud.addButton({ label: "Songbook", picture: "song", phone: "picture", hint: "Hear past performances and save the scores (B)",
        onClick: () => book.show(), news: () => ({ count: book.fresh, what: "new performances" }) });
      driver.addListener({
        event: (e) => book.hear(e),
        eventBaseline: (_, reason) => { if (reason === "reset" && book.open) book.show(); },
      });
      const linked = params.get("song");
      if (linked !== null) book.show(linked);
    }
    hud.addButton({ label: "Sound", picture: "sound", off: "silence", small: true,
      hint: () => flute.on ? "Mute the island" : "Turn on island sounds", active: () => flute.on, onClick: toggleSound });
    flute.device.addEventListener("change", () => hud.refreshButtons());
    document.addEventListener("visibilitychange", () => flute.device.visibility(document.hidden));
    // Let the button handle its own click first. Capturing pointerdown would turn sound
    // on and immediately off again when this was the first tap of a returning visitor.
    const unlock = () => {
      if (restore) {
        restore = false;
        flute.on = true;
      } else if (flute.device.enabled && !flute.on) flute.wake();
    };
    addEventListener("click", unlock);
    addEventListener("keydown", e => {
      if (e.key !== "Enter" && e.key !== " ") unlock();
    });
  }

  const work = new WorkView(document.body);
  /** Goes to something on the island, and stands before its face. */
  const lookAt = (id: string) => {
    const e = driver.store.entities.get(id);
    if (!e) return;
    const { position: { x, y, z }, yaw } = e.transform;
    showCard("inspection");
    scene.selected = e.work ? undefined : id;
    scene.rig.follow = undefined;
    scene.rig.go({ ...BOOKMARKS.creature!, target: [x, y + (e.trade ? 1.25 : 0.6), z], yaw: yaw + 0.35 });
    if (e.animal) follow(id);
    // Under a roof one would see only the roof.
    if (e.work && (scene.ground?.exterior(x, z)?.topY ?? y) > y + 1) work.show(e, itsName());
  };

  bindCameraInput(canvas, scene.rig, (x, y) => {
    if (lab) {
      const bed = scene.pickSupport(x, y);
      if (bed) lab.probe(bed);
    } else {
      const id = scene.pickTarget(x, y);
      if (id === undefined) return unpick();
      showCard("inspection");
      if (typeof id !== "string" || id === "sea") {
        surface = id;
        return;
      }
      const picked = driver.store.entities.get(id);
      const rule = world.workshop.objects.find((o) => o.itemType === picked?.placedItemType);
      if (picked?.work || (rule?.letterBox && letters)) {
        if (picked?.work) work.show(picked, itsName());
        else {
          hud.visible = true;
          letters!.open = true;
        }
        return;
      }
      scene.selected = id;
    }
  });
  addEventListener("keydown", (e) => {
    if (work.open || songbook?.open || e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement || e.target instanceof HTMLTextAreaElement || e.metaKey || e.ctrlKey || e.altKey) return;
    // Inside a card, Tab moves the focus, and the arrows move through its tabs or scroll its text.
    const inCard = e.target instanceof Element && e.target.closest(".card");
    if (e.key === "Tab" && (comparison || inCard || e.shiftKey)) return;
    if (e.key.startsWith("Arrow") && inCard && e.target.closest("[role=tablist],[role=tabpanel],[role=log]")) return;
    const k = e.key.toLowerCase();
    if (k === "q") scene.rig.rotate(Math.PI / 4);
    else if (k === "e") scene.rig.rotate(-Math.PI / 4);
    else if (k === "f") toggleFollow();
    else if (k === "p") scene.rig.togglePerspective();
    else if (k === "u") lookUp();
    else if (k === "h") hud.visible = !hud.visible;
    else if (k === "m") mind?.toggle();
    else if (k === "b") songbook?.show();
    else if (k === "r") again?.();
    else if (k === "g") toggleFullscreen();
    else if (k === "l" && letters) {
      // The letter must not land in the field that takes the focus.
      e.preventDefault();
      if (!letters.open) hud.visible = true;
      letters.open = !letters.open;
    } else if (k === "escape") {
      if (letters?.open) letters.open = false;
      else if (away?.seen) away.open = false;
      else if (scene.selected || surface) unpick();
      else if (hud.toolsOpen) hud.toggleTools();
      else if (mind?.open) mind.toggle();
    } else if (k === "tab") {
      e.preventDefault();
      toggleCinematic();
      hud.visible = !scene.rig.cinematic;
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
  let statusTimer = 0;
  const loop = (now: number) => {
    for (const m of transport.pump(now)) driver.receive(m, now);
    if (scene.ready) for (const pretend of [madeUpBeacon, madeUpDog, madeUpBoat]) if (pretend) document.body.dataset.pretended = pretend(driver.store, place, (upserts, speed) => {
      // Where the recording has them meanwhile is another place.
      for (const { id, transform: { position: at } } of upserts) {
        const samples = scene.interp.tracks.get(id)?.samples;
        samples?.splice(0, samples.length, ...samples.filter((s) => Math.hypot(s.x - at.x, s.z - at.z) < 3));
      }
      scene.interp.onDelta({
        upserts, poses: upserts.map((e) => ({ entityId: e.id, transform: e.transform, speedMetersPerSecond: e.animal ? speed : 0, ...(e.activity ? { activity: e.activity } : {}) })),
        simMillis: driver.store.simMillis,
      } as EntityDelta, now);
    })?.toFixed(1);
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
    if (voice) {
      const lying = driver.store.entities.get(CREATURE)?.creature?.asleep;
      // The cards hide in the cinematic view, but its words belong to the picture.
      const shown = scene.ready && (hud.visible || (scene.rig.cinematic && params.get("hud") !== "0"));
      voice.frame(now, shown ? scene.spotOf(CREATURE, lying ? LYING_METERS : HAT_METERS) : undefined);
    }
    const performanceHeard = songbook?.open ? songbook.frame(now) : undefined;
    if (flute && songbook?.open) flute.frame(performanceHeard);
    else if (flute && (live || madeUpDog || madeUpBeacon)) {
      const { playing } = scene, ear = playing && scene.hear(playing.id);
      // Between a throw and a catch there is nothing to hear from the float.
      const cast = scene.entities.cast(CREATURE), bank = cast && (cast.afloat ?? 0) < 1 && scene.hear(CREATURE);
      // Of several fires one hears the one that is loudest here.
      let fire: Burning | undefined;
      for (const { id, closed } of scene.entities.fires()) {
        const from = scene.hear(id), here = from && { ...from, closed };
        if (here && crackling(here) > (fire ? crackling(fire) : 0)) fire = here;
      }
      flute.frame(ear && hearing(ear.distance) > 0 ? { ...playing, ...ear } : undefined, bank && hearing(bank.distance) > 0 ? { ...bank, splash: cast.splash } : undefined, fire, calling());
    }
    if (weather && flute) {
      if (!scene.ready || !flute.on) ambience = undefined;
      else if (!ambience || now >= listenAt) {
        const [x, , z] = scene.rig.cur.target;
        const observed = driver.store.environment, env = observed && scene.pretend ? scene.pretend(observed) : observed;
        const fresh = (name: "wind_speed" | "air_temperature") => env?.variables.find(v => v.variable === name && v.freshness === "fresh")?.value;
        ambience = {
          ...waterside(scene.ground, x, z, scene.rig.distance),
          daylight: 1 - scene.lighting.night,
          wind: fresh("wind_speed") ?? 0,
          cold: env?.seasonalCondition === "freezing" || (fresh("air_temperature") ?? Infinity) < 6,
          sheltered: scene.cutaway.active,
        };
        listenAt = now + 250;
      }
      weather.frame({ rain: scene.rain.rain.shown, distance: scene.rig.distance, ambience, listening: !!performanceHeard });
      for (const { key, distance, x, z } of scene.phenomena.rolls) weather.thunder(key, distance, Math.sin(Math.atan2(x, -z) + scene.rig.cur.yaw));
    }
    if (now - statusTimer > 250 || (lab && scene.fieldFrame !== hudFrame)) {
      statusTimer = now;
      banner(...describe());
      if (!lab) dressFor(driver.store.environment?.daylight);
      work.update(driver.store.entities, itsName());
      if (scene.ready && hud.visible && driver.info.phase === "live") {
        const { tick, recentEvents } = driver.store;
        void visits?.look(Date.now(), { tick, cursor: driver.info.eventCursor, last: recentEvents.at(-1), deep: sync.store?.snowColumns.some((s) => s.level === 2) ?? false });
      }
    }
    if (hud.visible && (now - hudTimer > 250 || scene.fieldFrame !== hudFrame)) {
      hudFrame = scene.fieldFrame;
      hudTimer = now;
      const store = driver.store;
      updateLabControls?.();
      const environment = store.environment && scene.pretend ? scene.pretend(store.environment) : store.environment;
      const selected = scene.selected ? store.entities.get(scene.selected) : undefined;
      const ground = scene.ready && scene.ground;
      const scenery = ground && surface ? surfaceBlocks(surface, world, ground)
        : ground && selected?.kind === "water" && selected.waterBodyId ? waterBodyBlocks(selected.waterBodyId, world, ground)
        : ground && scene.selected ? sceneryBlocks(scene.selected, world, ground.store, selected, environment) : undefined;
      if (scene.ready && (scene.selected || surface) && !selected && !scenery) unpick();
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
        season: store.environment?.region ? seasonLabel(store.simMillis, world.clock, world.climate.yearLengthDays) : undefined,
        environment,
        water: sync.store?.water,
        creature: store.entities.get(CREATURE),
        at: store.entities.get(store.entities.get(CREATURE)?.activity?.targetEntityId ?? ""),
        name: nameOf(heard),
        minding: !!mind?.open && !!heard?.panel,
        events: store.recentEvents,
        metrics: () => scene.metrics.snapshot(scene.renderer),
        clip: scene.entities.creature(CREATURE)?.current,
        warnings: [...scene.lib.warnings, ...scene.entities.warnings],
        workshop: world.workshop,
        recipes: world.recipes,
        restorations: world.restorations,
        selected,
        scenery,
        streamName,
        replayPaused: !!replay && replayRate === 0,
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
  detail.id = "scene-status";
  detail.className = "error";
  detail.textContent = String((e as Error).stack ?? e);
  document.body.append(detail);
  throw e;
});
