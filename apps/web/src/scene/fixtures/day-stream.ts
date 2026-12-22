import type {
  Activity,
  ActionKind,
  Entity,
  EntityDelta,
  Environment,
  PoseUpdate,
  StreamMessage,
  WorldEvent,
  WorldEventPayload,
  WorldSnapshot,
} from "@symbios/contracts";
import { CURRENT_PROTOCOL_VERSION } from "@symbios/contracts";
import { WorldSnapshotFixtures } from "@symbios/contracts/fixtures";
import { WorldStore } from "../stream/world-store.ts";

/**
 * "A day on the island": a synthetic, contract-valid recording for the 0B art
 * slice. It is scripted, not simulated: a fixed list of actions with Go-like
 * lifecycle semantics (approach → perform → completed, durable events before
 * the deltas that show them, 10 Hz poses while moving, coalesced deltas while
 * still, 1 Hz environment, 2 s heartbeats).
 *
 * Positions are recorded 3D points on the island's block world (the starting
 * export, assets/runtime/world/island.blocks.json.gz): each Y is the top of the
 * block the point stands on. Nothing samples terrain at run time. Where the
 * support changes along a leg, the leg is split 2 mm past the block boundary,
 * and a walker takes a waypoint's Y only on reaching it, as Go's walk takes a
 * column's contact height when it enters the column (internal/world/walk_path.go,
 * advanceWalk). day-stream.test.ts checks every pose against the export.
 *
 * The day is compressed: one full timeOfDay cycle per DAY_SECONDS of sim time,
 * so a reviewer sees dawn, noon, dusk and night in ten minutes. Ticks stay at
 * 100 ms. It starts from the shared island-midmorning snapshot's entities.
 */

export const DAY_SECONDS = 600;
const STEP = 100;
const START_TOD = 0.2;
const EPOCH = "ep_0bday0000000000000000000001";
const WALL0 = 1796637600000;
const CREATURE = "ent_000001";
const BUSH = "ent_000010";
const OAK = "ent_000011";
const POND = "ent_000014";
const BED_ENTITY = "ent_000036";
const CARROT = "ent_000031";
/** The first ID the kernel issues on the installed island: its counter starts at 0 and skips the
 * creature, ent_000001 (internal/world/state.go, freeEntityID). The opening objects hold
 * ent_000032 to ent_000038. */
const NEW_CARROT = "ent_000002";

/** World metres: x, y (top of the supporting block), z. */
type XYZ = [number, number, number];

interface Step {
  /** Walk along these waypoints first (approach phase). */
  path?: XYZ[];
  action: ActionKind;
  target?: string;
  targetPosition?: XYZ;
  /** Perform duration in seconds (0: completes on arrival). */
  perform: number;
  /** Facing during perform (world yaw); default: toward the target. */
  face?: number;
  /** Effects applied when the action completes. */
  done?: (w: Script) => void;
  /** Effects at perform start. */
  start?: (w: Script) => void;
}

// Key places (world metres). The cottage (plan 6) stands on the yard with its door in the south
// (−Z) wall, x −10.5 to −9.5 at z 8 to 8.5; its plank floor is half a block above the yard, at 7 m.
// The creature sleeps on the floor beside the bed, at the cell the kernel's walk to the bed ends on.
// The yard around the cottage and the spawn pad is flat at 6.5 m.
const BED: XYZ = [-9.75, 7, 11.75];
const YARD: XYZ = [-10.5, 6.5, 6.5];

// Down the aisle to the doorway, then out onto the yard: the floor's edge is z 8.
const OUT_OF_COTTAGE: XYZ[] = [BED, [-9.75, 7, 8.25], [-10.25, 7, 8.25], [-10.25, 6.5, 7.998], YARD];
const INTO_COTTAGE: XYZ[] = [YARD, [-10.25, 7, 8.002], [-9.75, 7, 8.25], BED];
/** The kitchen garden's crown, where the carrot seed goes in. */
const SEED_BED: XYZ = [5.25, 5.5, 10.25];

// The legs between the cottage and the places below follow the kernel's walk planner on the W2.2
// island (internal/world/walk_path.go), its turns merged where a straight line stays on one
// height. The terraces east of the yard fall half a block a metre to the kitchen garden and the
// pond.
function script(): Step[] {
  return [
    { action: "sleep", target: BED_ENTITY, perform: 36, face: Math.PI / 2, done: (w) => w.wake() },
    { action: "wait", perform: 4 },
    {
      // Down the terraces to the garden's south edge, below the carrot's crown.
      path: [...OUT_OF_COTTAGE, [-1.998, 6, 6.75], [-0.998, 5.5, 6.75], [0.002, 5, 6.75], [1.002, 4.5, 6.75], [3.25, 4.5, 6.75], [3.25, 5, 7.002], [3.25, 5, 7.95]],
      action: "water",
      target: CARROT,
      perform: 7,
      done: (w) => w.growCarrot(0.25),
    },
    {
      path: [[7.75, 5, 7.75], [9.75, 5, 11.25], [11.002, 4.5, 11.75], [11.75, 4, 13.002], [11.75, 4, 13.75], [12.002, 3.5, 13.75], [12.25, 3.5, 14.75]],
      action: "gather",
      target: BUSH,
      perform: 9,
      done: (w) => {
        w.resource(BUSH, -3);
        w.inventory("food.berry", 3);
      },
    },
    {
      action: "eat",
      perform: 5,
      face: 0.5,
      start: (w) => w.hold("food.berry"),
      done: (w) => {
        w.hold(undefined);
        w.inventory("food.berry", -1);
        w.need("satiety", 0.22);
      },
    },
    {
      // Down the meadow's steps to the pond's west bank.
      path: [[12.75, 4, 12.998], [12.75, 3.5, 7.998], [12.75, 3, 6.998], [13.75, 3, 5.25]],
      action: "drink",
      target: POND,
      perform: 7,
      done: (w) => w.need("hydration", 0.62),
    },
    {
      // North along the pond, then west up the steps to the old oak's south side.
      path: [[13.25, 3.5, -2.002], [7.998, 4, -8.25], [3.998, 4.5, -8.25], [-0.002, 5, -8.25], [-6.002, 5.5, -8.25], [-9.85, 5.5, -8.45]],
      action: "gather",
      target: OAK,
      perform: 10,
      done: (w) => {
        w.resource(OAK, -2);
        w.inventory("material.twig", 2);
      },
    },
    { action: "inspect", target: OAK, perform: 5 },
    {
      path: [[-4.25, 5.5, -0.75], [-1.998, 6, -0.25], [1.75, 6, -0.25], [1.75, 6.5, 0.002], [1.75, 6.5, 2.75]],
      action: "rest",
      perform: 38,
      face: Math.PI,
      done: (w) => w.need("energy", 0.08),
    },
    {
      // Down the terraces onto the kitchen garden's crown.
      path: [[5.75, 6.5, 3.75], [5.75, 6, 4.002], [5.75, 6, 4.75], [6.002, 5.5, 4.75], [6.25, 5, 5.002], [6.25, 4.5, 6.002], [5.25, 5, 7.002], [5.25, 5.5, 9.002], [5.25, 5.5, 9.45]],
      action: "plant",
      targetPosition: SEED_BED,
      perform: 6,
      done: (w) => {
        w.inventory("seed.carrot", -1);
        w.plant();
      },
    },
    {
      path: [[3.25, 5, 12.002], [3.25, 4.5, 14.002], [3.0301, 4.5, 17.4097]],
      action: "rest",
      perform: 76,
      face: 0.2,
      // This recording keeps the exported block projection fixed. Only the
      // demonstration entity created above can change stage independently.
      start: (w) => w.growStage(NEW_CARROT, "sprout"),
    },
    {
      path: [[3.25, 4.5, 14.25], [0.998, 5, 13.25], [-0.002, 5.5, 13.25], [-1.002, 6, 13.25], [-1.75, 6, 6.75], [-2.002, 6.5, 6.75], ...INTO_COTTAGE],
      action: "sleep",
      target: BED_ENTITY,
      perform: 600,
      face: Math.PI / 2,
      start: (w) => w.sleep(),
    },
  ];
}

/** Builds the recording and helpers to snapshot or seek into it. */
export class DayStream {
  readonly messages: StreamMessage[] = [];
  readonly history: WorldEvent[] = [];
  readonly durationMillis = DAY_SECONDS * 1000;
  readonly epoch = EPOCH;

  constructor() {
    const s = new Script();
    s.run(script());
    this.messages = s.out;
    this.history = s.events;
  }

  /** hello + snapshot at `simMillis` + the rest of the recording (seek). */
  from(simMillis: number): StreamMessage[] {
    const first = this.messages[1];
    if (!first || first.type !== "snapshot" || simMillis <= first.snapshot.simMillis) return this.messages;
    const snap = this.snapshotAt(simMillis);
    const rest = this.messages.filter((m) => m.type !== "hello" && m.type !== "snapshot" && stamp(m) > snap.simMillis);
    return [this.messages[0]!, { type: "snapshot", snapshot: snap }, ...rest];
  }

  /** State a server would snapshot at `simMillis` (used for seek and resync answers). */
  snapshotAt(simMillis: number): WorldSnapshot {
    const store = new WorldStore();
    let cursor = 0;
    let rev = 0;
    let blocks = WorldSnapshotFixtures["island-midmorning"]!.blocks;
    for (const m of this.messages) {
      if (m.type === "snapshot") {
        store.applySnapshot(m.snapshot);
        blocks = m.snapshot.blocks;
        cursor = m.snapshot.eventCursor;
        rev = m.snapshot.revision;
        continue;
      }
      if (stamp(m) > simMillis) break;
      if (m.type === "delta") {
        store.applyDelta(m.delta);
        rev = m.delta.revision;
      } else if (m.type === "event") cursor = m.event.seq;
      else if (m.type === "heartbeat") blocks = m.blocks;
    }
    return {
      protocolVersion: CURRENT_PROTOCOL_VERSION,
      worldId: "wld_island",
      epoch: EPOCH,
      revision: rev,
      blocks: { ...blocks },
      tick: store.tick,
      simMillis: store.simMillis,
      wallUnixMillis: WALL0 + store.simMillis,
      eventCursor: cursor,
      entities: store.sortedIds().map((id) => structuredClone(store.entities.get(id)!)),
      environment: structuredClone(store.environment!),
      status: structuredClone(store.status!),
    };
  }
}

function stamp(m: StreamMessage): number {
  switch (m.type) {
    case "delta":
      return m.delta.simMillis;
    case "event":
      return m.event.simMillis;
    case "snapshot":
      return m.snapshot.simMillis;
    case "heartbeat":
      return m.tick * STEP;
    default:
      return 0;
  }
}

export class Script {
  readonly out: StreamMessage[] = [];
  readonly events: WorldEvent[] = [];
  readonly #ents = new Map<string, Entity>();
  #tick: number;
  readonly #tick0: number;
  #rev = 1;
  #seq = 0;
  #cmd = 0;
  /** Entities changed since the last delta (sent as upserts). */
  readonly #dirty = new Set<string>();
  #pose: PoseUpdate | undefined;
  #lastPoseTick = -1;
  #lastEnvTick = -1;
  #lastHeartbeat = 0;
  #speed = 0;

  constructor() {
    const base = WorldSnapshotFixtures["island-midmorning"]!;
    this.#tick0 = base.tick;
    this.#tick = base.tick;
    for (const e of base.entities) this.#ents.set(e.id, structuredClone(e));
    const c = this.#creature();
    c.creature!.asleep = true;
    c.creature!.needs = { satiety: 0.62, hydration: 0.31, energy: 0.55, health: 0.98 };
    this.#place(c, BED, Math.PI);
    const snapshot: WorldSnapshot = {
      blocks: { ...base.blocks },
      protocolVersion: CURRENT_PROTOCOL_VERSION,
      worldId: "wld_island",
      epoch: EPOCH,
      revision: this.#rev,
      tick: this.#tick,
      simMillis: this.#tick * STEP,
      wallUnixMillis: WALL0 + this.#tick * STEP,
      eventCursor: 0,
      entities: [...this.#ents.keys()].sort().map((id) => structuredClone(this.#ents.get(id)!)),
      environment: this.#environment(),
      status: { simulation: "running", cognition: "online", telemetry: "synthetic_only", timeScale: 1 },
    };
    this.out.push(
      { type: "hello", protocolVersion: CURRENT_PROTOCOL_VERSION, worldId: "wld_island", epoch: EPOCH, serverUnixMillis: WALL0 + this.#tick * STEP, stepMillis: STEP, heartbeatIntervalMillis: 2000, resume: "snapshot" },
      { type: "snapshot", snapshot },
    );
  }

  run(steps: Step[]): void {
    for (const st of steps) {
      const commandId = `cmd_0bday${String(++this.#cmd).padStart(20, "0")}`;
      const startedTick = this.#tick;
      const targetPosition = st.targetPosition;
      const base: Omit<Activity, "phase" | "progress"> = {
        commandId,
        kind: st.action,
        startedTick,
        ...(st.target ? { targetEntityId: st.target } : {}),
        ...(targetPosition ? { targetPosition: { x: targetPosition[0], y: targetPosition[1], z: targetPosition[2] } } : {}),
      };
      this.#event({ type: "action_status_changed", commandId, kind: st.action, status: "accepted", issuer: "test_script" }, commandId, st.target);
      this.#event({ type: "action_status_changed", commandId, kind: st.action, status: "running", issuer: "test_script" }, commandId, st.target);
      if (st.path) this.#walk(st.path, { ...base, phase: "approach", progress: 0 });
      st.start?.(this);
      const c = this.#creature();
      const yaw = st.face ?? this.#faceTarget(st);
      this.#setPose(c, here(c), yaw, 0, { ...base, phase: "perform", progress: 0 });
      const endTick = this.#tick0 + DAY_SECONDS * 10;
      const n = Math.round(st.perform * 10);
      let cut = false;
      for (let i = 1; i <= n; i++) {
        if (this.#tick >= endTick) {
          // The recording ends mid-action: the activity stays in perform.
          cut = true;
          break;
        }
        this.#advance();
        // Long sleeps report progress at a coarser rate.
        const every = st.perform > 60 ? 20 : 5;
        if (i % every === 0 || i === n) this.#setPose(c, here(c), yaw, 0, { ...base, phase: "perform", progress: Math.min(1, i / n) });
        if (st.action === "sleep" && i % 50 === 0) this.#needDrift("energy", 0.012);
        this.#flush();
      }
      if (cut) break;
      // Outcome tick: durable events first, then the delta that shows them (ADR 0005 rule 4).
      this.#advance();
      st.done?.(this);
      this.#event({ type: "action_status_changed", commandId, kind: st.action, status: "completed", issuer: "test_script" }, commandId, st.target);
      // Completion clears the activity (pose without activity means idle).
      this.#setPose(c, here(c), yaw, 0, undefined);
      this.#flush();
    }
  }

  // ---- effects used by the script -------------------------------------------------

  wake(): void {
    const c = this.#creature();
    c.creature!.asleep = false;
    this.#dirty.add(c.id);
  }

  sleep(): void {
    const c = this.#creature();
    c.creature!.asleep = true;
    this.#dirty.add(c.id);
  }

  hold(item: string | undefined): void {
    const c = this.#creature();
    if (item) c.creature!.heldItem = item;
    else delete c.creature!.heldItem;
    this.#dirty.add(c.id);
  }

  inventory(itemType: string, delta: number): void {
    const c = this.#creature();
    const items = c.inventory!.items;
    const st = items.find((i) => i.itemType === itemType);
    const after = (st?.quantity ?? 0) + delta;
    if (st && after <= 0) items.splice(items.indexOf(st), 1);
    else if (st) st.quantity = after;
    else items.push({ itemType, quantity: after });
    items.sort((a, b) => (a.itemType < b.itemType ? -1 : 1));
    this.#event({ type: "inventory_changed", entityId: c.id, itemType, delta, quantityAfter: Math.max(0, after) }, undefined, c.id);
    this.#dirty.add(c.id);
  }

  resource(id: string, delta: number): void {
    const e = this.#ents.get(id)!;
    e.resource!.quantity = Math.max(0, e.resource!.quantity + delta);
    this.#event({ type: "resource_changed", entityId: id, resourceType: e.resource!.resourceType, delta, quantityAfter: e.resource!.quantity }, undefined, id);
    this.#dirty.add(id);
  }

  need(k: "satiety" | "hydration" | "energy" | "health", delta: number): void {
    const c = this.#creature();
    const before = c.creature!.needs[k];
    const after = Math.min(1, Math.max(0, Math.round((before + delta) * 1000) / 1000));
    c.creature!.needs[k] = after;
    const band = (v: number) => (v < 0.15 ? "critical" : v < 0.35 ? "low" : "satisfied");
    if (band(before) !== band(after)) this.#event({ type: "need_band_changed", creatureId: c.id, need: k, band: band(after), level: after }, undefined, c.id);
    this.#dirty.add(c.id);
  }

  growCarrot(progress: number): void {
    const e = this.#ents.get(CARROT)!;
    e.growth!.progress = Math.min(1, Math.round((e.growth!.progress + progress) * 100) / 100);
    this.#dirty.add(CARROT);
  }

  growStage(id: string, to: "sprout"): void {
    const e = this.#ents.get(id)!;
    const from = e.growth!.stage;
    e.growth = { ...e.growth!, stage: to, progress: 0.05 };
    this.#event({ type: "growth_stage_changed", entityId: id, from, to }, undefined, id);
    this.#dirty.add(id);
  }

  plant(): void {
    const e: Entity = {
      id: NEW_CARROT,
      kind: "flora",
      assetId: "flora.carrot",
      transform: { position: { x: SEED_BED[0], y: SEED_BED[1], z: SEED_BED[2] }, yaw: 0 },
      label: "carrot seed",
      affordances: ["inspect", "water"],
      growth: { stage: "seed", progress: 0, plantedTick: this.#tick },
    };
    this.#ents.set(e.id, e);
    this.#event({ type: "entity_created", entityId: e.id, kind: e.kind, assetId: e.assetId, transform: e.transform }, undefined, e.id);
    this.#dirty.add(e.id);
  }

  // ---- internals -------------------------------------------------------------------

  #creature(): Entity {
    return this.#ents.get(CREATURE)!;
  }

  #place(e: Entity, p: XYZ, yaw: number): void {
    e.transform = { position: { x: round(p[0]), y: p[1], z: round(p[2]) }, yaw: Math.max(-3.1415926, Math.min(3.1415926, round(wrap(yaw)))) };
  }

  #faceTarget(st: Step): number {
    const c = this.#creature().transform;
    let tx: number | undefined;
    let tz: number | undefined;
    if (st.target) {
      const t = this.#ents.get(st.target)!.transform.position;
      tx = t.x;
      tz = t.z;
    } else if (st.targetPosition) [tx, , tz] = st.targetPosition;
    if (tx === undefined || tz === undefined) return c.yaw;
    return Math.atan2(tx - c.position.x, tz - c.position.z);
  }

  #walk(path: XYZ[], activity: Activity): void {
    const c = this.#creature();
    const speed = 1.2;
    for (const wp of path) {
      const from = here(c);
      const dist = Math.hypot(wp[0] - from[0], wp[2] - from[2]);
      if (dist < 1e-6) continue;
      const yaw = Math.atan2(wp[0] - from[0], wp[2] - from[2]);
      const ticks = Math.max(1, Math.ceil(dist / (speed * STEP / 1000)));
      for (let i = 1; i <= ticks; i++) {
        this.#advance();
        const f = i / ticks;
        // The leg keeps its start's support until it reaches the waypoint (see the header).
        const y = i === ticks ? wp[1] : from[1];
        this.#setPose(c, [from[0] + (wp[0] - from[0]) * f, y, from[2] + (wp[2] - from[2]) * f], yaw, speed, activity);
        this.#flush();
      }
    }
  }

  #setPose(c: Entity, p: XYZ, yaw: number, speed: number, activity: Activity | undefined): void {
    this.#place(c, p, yaw);
    if (activity) c.activity = structuredClone(activity);
    else delete c.activity;
    this.#speed = speed;
    this.#pose = {
      entityId: c.id,
      transform: structuredClone(c.transform),
      speedMetersPerSecond: speed,
      ...(activity ? { activity: structuredClone(activity) } : {}),
    };
  }

  #advance(): void {
    this.#tick++;
    // Slow need drift while awake (scripted, for the HUD only).
    if (this.#tick % 100 === 0 && !this.#creature().creature!.asleep) {
      this.#needDrift("satiety", -0.006);
      this.#needDrift("hydration", -0.008);
      this.#needDrift("energy", -0.005);
    }
  }

  #needDrift(k: "satiety" | "hydration" | "energy", d: number): void {
    this.need(k, d);
  }

  #event(payload: WorldEventPayload, correlationId?: string, subject?: string): void {
    const e: WorldEvent = {
      seq: ++this.#seq,
      worldId: "wld_island",
      tick: this.#tick,
      simMillis: this.#tick * STEP,
      wallUnixMillis: WALL0 + this.#tick * STEP,
      actorId: CREATURE,
      subjectIds: [...new Set([CREATURE, ...(subject ? [subject] : [])])],
      ...(correlationId ? { correlationId } : {}),
      payload,
    };
    this.events.push(e);
    this.out.push({ type: "event", event: e });
  }

  #environment(): Environment {
    const sim = this.#tick * STEP;
    const tod = (((START_TOD + (sim - this.#tick0 * STEP) / (DAY_SECONDS * 1000)) % 1) + 1) % 1;
    const sunUp = Math.sin((tod - 0.25) * Math.PI * 2);
    // Fair weather: a few clouds in the morning, more after noon, and a light wind. What they take from
    // the daylight is the kernel's law (weather.go, transmittedLight).
    const cloud = Math.round((0.3 + 0.14 * Math.sin((tod - 0.35) * Math.PI * 2)) * 1000) / 1000;
    const daylight = Math.round(Math.min(1, Math.max(0, sunUp * 1.25 + 0.08)) * (1 - 0.75 * cloud) * 1000) / 1000;
    const temp = Math.round((14 + 7 * Math.max(-0.4, sunUp)) * 10) / 10;
    return {
      timeOfDay: Math.round(tod * 1e5) / 1e5,
      daylight,
      variables: [
        { variable: "daylight", value: daylight, unit: "relative", source: "simulated", freshness: "fresh", updatedTick: this.#tick, mappingVersion: 1 },
        { variable: "air_temperature", value: temp, unit: "celsius", source: "simulated", freshness: "fresh", updatedTick: this.#tick, mappingVersion: 1 },
        { variable: "humidity", value: Math.round((68 - 12 * Math.max(0, sunUp)) * 10) / 10, unit: "percent", source: "simulated", freshness: "fresh", updatedTick: this.#tick, mappingVersion: 1 },
        { variable: "cloud_cover", value: cloud, unit: "relative", source: "simulated", freshness: "fresh", updatedTick: this.#tick, mappingVersion: 1 },
        { variable: "wind_speed", value: 3, unit: "meters_per_second", source: "simulated", freshness: "fresh", updatedTick: this.#tick, mappingVersion: 1 },
      ],
    };
  }

  /** Emits the delta for this tick if anything is due, then a heartbeat every 2 s. */
  #flush(): void {
    const moving = this.#speed > 0;
    const poseDue = this.#pose && (moving || this.#tick - this.#lastPoseTick >= 5 || !this.#pose.activity);
    const envDue = this.#tick - this.#lastEnvTick >= 10;
    if (this.#dirty.size || poseDue || envDue) {
      const d: EntityDelta = {
        worldId: "wld_island",
        epoch: EPOCH,
        revision: this.#rev + 1,
        baseRevision: this.#rev,
        tick: this.#tick,
        simMillis: this.#tick * STEP,
      };
      if (this.#dirty.size) d.upserts = [...this.#dirty].sort().map((id) => structuredClone(this.#ents.get(id)!));
      if (poseDue && this.#pose) {
        d.poses = [this.#pose];
        this.#pose = undefined;
        this.#lastPoseTick = this.#tick;
      }
      if (envDue) {
        d.environment = this.#environment();
        this.#lastEnvTick = this.#tick;
      }
      this.#rev++;
      this.#dirty.clear();
      this.out.push({ type: "delta", delta: d });
    }
    if (this.#tick - this.#lastHeartbeat >= 20) {
      this.#lastHeartbeat = this.#tick;
      this.out.push({ type: "heartbeat", blocks: { ...WorldSnapshotFixtures["island-midmorning"]!.blocks }, serverUnixMillis: WALL0 + this.#tick * STEP, epoch: EPOCH, tick: this.#tick, revision: this.#rev, eventCursor: this.#seq });
    }
  }
}

function here(e: Entity): XYZ {
  const p = e.transform.position;
  return [p.x, p.y, p.z];
}

function round(v: number): number {
  return Math.round(v * 1e4) / 1e4;
}

function wrap(a: number): number {
  let r = (a + Math.PI) % (Math.PI * 2);
  if (r < 0) r += Math.PI * 2;
  const w = r - Math.PI;
  // Yaw schema bound is ±3.1415927.
  return Math.max(-3.1415926, Math.min(3.1415926, w));
}
