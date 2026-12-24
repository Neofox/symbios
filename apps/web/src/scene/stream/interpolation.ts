import type { Activity, Entity, EntityDelta, Slug, WorldSnapshot } from "@symbios/contracts";

/**
 * Pose interpolation for the observer (architecture §5 "Real-time rendering").
 *
 * Authoritative poses arrive as samples stamped with server simMillis. The
 * renderer plays them back `delayMillis` behind its estimate of server time and
 * interpolates between the two samples that bracket that render time.
 *
 * Rules:
 * - Never extrapolate. Past the newest sample the pose holds. A stale or
 *   resyncing connection therefore freezes motion instead of inventing it.
 * - Corrections are speed-capped. When the target jumps (a coalesced delta, a
 *   resync snapshot), the visual pose catches up at a bounded speed instead of
 *   teleporting. Only jumps beyond `snapDistanceMeters` snap. A walk over a step
 *   keeps its pace: its height, which the server changes at once, takes what the
 *   cap leaves over.
 * - Activity and held item switch together. Animation picks a clip from
 *   the sampled activity and actual movement, so a held pose never walks.
 *
 * Pure TypeScript: no DOM, no WebGL, unit-tested under node.
 */

export interface PoseSample {
  /** Server simulated time of the sample (ms). */
  t: number;
  x: number;
  y: number;
  z: number;
  yaw: number;
  speed: number;
  activity: Activity | undefined;
  heldItem: Slug | undefined;
}

export interface VisualPose {
  x: number;
  y: number;
  z: number;
  yaw: number;
  /** Measured visual speed over the last update (m/s), for gait selection. */
  visualSpeed: number;
  /** Authoritative speed of the sample being played. */
  speed: number;
  activity: Activity | undefined;
  heldItem: Slug | undefined;
  /** True while the visual pose lags its target by more than a few cm. */
  catchingUp: boolean;
}

export interface InterpolatorOptions {
  delayMillis: number;
  /** Lower bound for the catch-up speed (m/s). */
  minCorrectionSpeed: number;
  /** Catch-up speed as a multiple of the sample's authoritative speed. */
  correctionSpeedFactor: number;
  snapDistanceMeters: number;
  /** The height of one block. The server changes a walker's height by it at once. */
  stepMeters: number;
  maxYawRate: number;
  maxSamplesPerEntity: number;
}

export const defaultInterpolatorOptions: InterpolatorOptions = {
  delayMillis: 150,
  minCorrectionSpeed: 2.2,
  correctionSpeedFactor: 2,
  snapDistanceMeters: 10,
  stepMeters: 0.5,
  maxYawRate: 7,
  maxSamplesPerEntity: 48,
};

/** A snapshot this far after the newest sample shows another moment. */
const SEEK_MILLIS = 2000;

const TAU = Math.PI * 2;

export function wrapAngle(a: number): number {
  let r = (a + Math.PI) % TAU;
  if (r < 0) r += TAU;
  return r - Math.PI;
}

export function lerpAngle(a: number, b: number, t: number): number {
  return a + wrapAngle(b - a) * t;
}

/** Bounded, time-ordered sample buffer for one entity. */
export class PoseTrack {
  readonly samples: PoseSample[] = [];
  readonly max: number;

  constructor(max: number) {
    this.max = max;
  }

  push(s: PoseSample): void {
    const last = this.samples[this.samples.length - 1];
    if (last && s.t < last.t) {
      // Out-of-order sample within one epoch cannot happen after StreamTracker,
      // but a resync snapshot can move time backwards: start over.
      this.samples.length = 0;
    } else if (last && s.t === last.t) {
      this.samples[this.samples.length - 1] = s;
      return;
    }
    this.samples.push(s);
    if (this.samples.length > this.max) this.samples.shift();
  }

  latest(): PoseSample | undefined {
    return this.samples[this.samples.length - 1];
  }

  /** Writes the interpolated pose at render time `t` into `out`. Holds past the ends. */
  sampleAt(t: number, out: PoseSample): boolean {
    const n = this.samples.length;
    if (n === 0) return false;
    const first = this.samples[0]!;
    const last = this.samples[n - 1]!;
    if (t <= first.t || n === 1) return copySample(first, out);
    if (t >= last.t) return copySample(last, out);
    // Linear scan from the end: render time sits near the newest samples.
    let i = n - 1;
    while (i > 0 && this.samples[i - 1]!.t > t) i--;
    const a = this.samples[i - 1]!;
    const b = this.samples[i]!;
    const f = b.t === a.t ? 1 : (t - a.t) / (b.t - a.t);
    out.t = t;
    out.x = a.x + (b.x - a.x) * f;
    out.y = a.y + (b.y - a.y) * f;
    out.z = a.z + (b.z - a.z) * f;
    out.yaw = lerpAngle(a.yaw, b.yaw, f);
    out.speed = a.speed;
    // Both discrete fields stay at a's values throughout [a, b).
    out.activity = a.activity;
    out.heldItem = a.heldItem;
    return true;
  }

  /** Drops samples older than the one bracketing `t` (keeps the buffer short). */
  trimBefore(t: number): void {
    let k = 0;
    while (k + 1 < this.samples.length && this.samples[k + 1]!.t <= t) k++;
    if (k > 0) this.samples.splice(0, k);
  }
}

function copySample(s: PoseSample, out: PoseSample): true {
  out.t = s.t;
  out.x = s.x;
  out.y = s.y;
  out.z = s.z;
  out.yaw = s.yaw;
  out.speed = s.speed;
  out.activity = s.activity;
  out.heldItem = s.heldItem;
  return true;
}

/**
 * Maps local wall time to server simulated time. The offset is the smallest
 * (wall − sim) seen recently: the least-delayed arrival is the best estimate of
 * transport latency, and later (jittered) arrivals do not push playback back.
 */
export class SimClock {
  #offsets: number[] = [];
  #windowSize: number;
  #offset: number | undefined;

  constructor(windowSize = 24) {
    this.#windowSize = windowSize;
  }

  get ready(): boolean {
    return this.#offset !== undefined;
  }

  reset(): void {
    this.#offsets.length = 0;
    this.#offset = undefined;
  }

  observe(simMillis: number, wallMillis: number): void {
    this.#offsets.push(wallMillis - simMillis);
    if (this.#offsets.length > this.#windowSize) this.#offsets.shift();
    let min = Infinity;
    for (const o of this.#offsets) if (o < min) min = o;
    this.#offset = min;
  }

  simAt(wallMillis: number): number {
    return this.#offset === undefined ? 0 : wallMillis - this.#offset;
  }
}

function sampleFromEntity(e: Entity, t: number, speed: number): PoseSample {
  const p = e.transform.position;
  return { t, x: p.x, y: p.y, z: p.z, yaw: e.transform.yaw, speed, activity: e.activity, heldItem: e.creature?.heldItem };
}

export class PoseInterpolator {
  readonly opts: InterpolatorOptions;
  readonly clock = new SimClock();
  readonly tracks = new Map<string, PoseTrack>();
  readonly visuals = new Map<string, VisualPose>();
  #scratch: PoseSample = { t: 0, x: 0, y: 0, z: 0, yaw: 0, speed: 0, activity: undefined, heldItem: undefined };
  #renderTime = 0;
  #frozen = false;

  constructor(opts: Partial<InterpolatorOptions> = {}) {
    this.opts = { ...defaultInterpolatorOptions, ...opts };
  }

  /** Server time currently being rendered. */
  get renderTime(): number {
    return this.#renderTime;
  }

  /**
   * A snapshot replaces every track. Existing visual poses are kept so the
   * renderer blends from where the entity was drawn to where it now is.
   */
  onSnapshot(s: WorldSnapshot, wallMillis: number): void {
    this.#replace(s.simMillis, s.entities, wallMillis);
  }

  /** Whether a snapshot at `simMillis` is a seek or follows a long gap, and is not the next moment of what came before. */
  jumpsTo(simMillis: number): boolean {
    const last = this.#newestSampleTime();
    return simMillis < last || simMillis > last + SEEK_MILLIS;
  }

  /** A comparison driver can already hold a snapshot. Never blend two timelines. */
  switchLab(simMillis: number, entities: Iterable<Entity>, wallMillis: number): void {
    this.visuals.clear();
    this.#replace(simMillis, entities, wallMillis);
  }

  #replace(simMillis: number, entities: Iterable<Entity>, wallMillis: number): void {
    this.clock.reset();
    this.clock.observe(simMillis, wallMillis);
    this.tracks.clear();
    const ids = new Set<string>();
    for (const e of entities) {
      ids.add(e.id);
      this.#track(e.id).push(sampleFromEntity(e, simMillis, 0));
    }
    for (const id of [...this.visuals.keys()]) if (!ids.has(id)) this.visuals.delete(id);
    this.#renderTime = simMillis;
  }

  onDelta(d: EntityDelta, wallMillis: number): void {
    this.clock.observe(d.simMillis, wallMillis);
    // As in WorldStore, apply upserts before poses. PoseTrack replaces
    // samples at the same time, keeping the upsert's tool (including a
    // cleared hand) while a pose alone inherits the previous tool.
    for (const e of d.upserts ?? []) {
      const track = this.#track(e.id);
      track.push(sampleFromEntity(e, d.simMillis, track.latest()?.speed ?? 0));
    }
    for (const p of d.poses ?? []) {
      const track = this.#track(p.entityId);
      const pos = p.transform.position;
      track.push({
        t: d.simMillis,
        x: pos.x,
        y: pos.y,
        z: pos.z,
        yaw: p.transform.yaw,
        speed: p.speedMetersPerSecond,
        activity: p.activity,
        heldItem: track.latest()?.heldItem,
      });
    }
    for (const id of d.removals ?? []) {
      this.tracks.delete(id);
      this.visuals.delete(id);
    }
  }

  /** New connection: transport latency may differ, so re-estimate the clock. */
  onHello(): void {
    this.clock.reset();
  }

  /** Heartbeats advance the clock estimate even when nothing moves. */
  onHeartbeat(simMillis: number, wallMillis: number): void {
    this.clock.observe(simMillis, wallMillis);
  }

  /** Stale or resyncing connection: play out received samples, then hold. */
  setFrozen(frozen: boolean): void {
    this.#frozen = frozen;
  }

  /**
   * Advances every visual pose to wall time `wallMillis`. `dtMillis` is the
   * frame delta used for the speed-capped correction.
   */
  update(wallMillis: number, dtMillis: number): void {
    if (this.clock.ready) {
      let t = this.clock.simAt(wallMillis) - this.opts.delayMillis;
      // Frozen (stale, resyncing, disconnected): finish playing what was
      // received, then hold. Never advance past the newest sample.
      if (this.#frozen) t = Math.min(t, this.#newestSampleTime());
      // Render time never runs backwards within one snapshot lineage.
      if (t > this.#renderTime) this.#renderTime = t;
    }
    const dt = Math.max(0, Math.min(dtMillis, 250)) / 1000;
    const target = this.#scratch;
    for (const [id, track] of this.tracks) {
      if (!track.sampleAt(this.#renderTime, target)) continue;
      track.trimBefore(this.#renderTime);
      let v = this.visuals.get(id);
      if (!v) {
        v = { x: target.x, y: target.y, z: target.z, yaw: target.yaw, visualSpeed: 0, speed: target.speed, activity: target.activity, heldItem: target.heldItem, catchingUp: false };
        this.visuals.set(id, v);
        continue;
      }
      const dx = target.x - v.x;
      const dy = target.y - v.y;
      const dz = target.z - v.z;
      const dist = Math.hypot(dx, dy, dz);
      const px = v.x;
      const pz = v.z;
      if (dist > this.opts.snapDistanceMeters || dt === 0) {
        v.x = target.x;
        v.y = target.y;
        v.z = target.z;
        v.catchingUp = false;
      } else {
        const cap = Math.max(this.opts.minCorrectionSpeed, target.speed * this.opts.correctionSpeedFactor) * dt;
        const across = Math.hypot(dx, dz);
        if (dist <= cap) {
          v.x = target.x;
          v.y = target.y;
          v.z = target.z;
        } else if (across <= cap || (across <= this.opts.stepMeters && Math.abs(dy) <= this.opts.stepMeters)) {
          // A step, not a jump: the walk goes first and its height takes what is left.
          const walked = Math.min(across, cap), left = Math.sqrt(cap * cap - walked * walked);
          if (across > 0) {
            v.x += (dx * walked) / across;
            v.z += (dz * walked) / across;
          }
          v.y += Math.max(-left, Math.min(left, dy));
        } else {
          const k = cap / dist;
          v.x += dx * k;
          v.y += dy * k;
          v.z += dz * k;
        }
        v.catchingUp = dist - cap > 0.05;
      }
      const moved = Math.hypot(v.x - px, v.z - pz);
      const inst = dt > 0 ? moved / dt : 0;
      // Smooth measured speed so gait selection does not flicker.
      // With no time passing (a paused lab) the pose is held, and a held pose never walks.
      v.visualSpeed = dt > 0 ? v.visualSpeed + (inst - v.visualSpeed) * Math.min(1, dt * 10) : 0;
      // Face the direction of a catch-up move; otherwise follow the authoritative yaw.
      const desiredYaw = v.catchingUp && moved > 1e-4 ? Math.atan2(v.x - px, v.z - pz) : target.yaw;
      const dyaw = wrapAngle(desiredYaw - v.yaw);
      const maxTurn = this.opts.maxYawRate * dt;
      v.yaw = dt === 0 ? desiredYaw : wrapAngle(v.yaw + Math.max(-maxTurn, Math.min(maxTurn, dyaw)));
      v.speed = target.speed;
      v.activity = target.activity;
      v.heldItem = target.heldItem;
    }
  }

  /**
   * Where `id` walks from its drawn pose: the points the stream has already given, then, while it is still
   * on its way, up to `metres` more along its heading. It does not walk past the place it goes to. An animal
   * has no activity that says where to: `goesOn` is that it walks.
   */
  way(id: string, metres: number, goesOn = false): { x: number; z: number }[] {
    const track = this.tracks.get(id);
    const last = track?.latest();
    if (!track || !last) return [];
    const points = track.samples.filter((s) => s === last || s.t > this.#renderTime).map(({ x, z }) => ({ x, z }));
    if (last.activity?.phase !== "approach" && !goesOn) return points;
    const sin = Math.sin(last.yaw), cos = Math.cos(last.yaw);
    const { targetPosition, targetEntityId }: Partial<Activity> = last.activity ?? {};
    const goal = targetPosition ?? this.tracks.get(targetEntityId ?? "")?.latest();
    const left = goal ? (goal.x - last.x) * sin + (goal.z - last.z) * cos : Infinity;
    // Heading away from its goal it is on a detour, and goes on.
    const on = left < -0.01 ? metres : Math.max(0, Math.min(metres, left));
    points.push({ x: last.x + sin * on, z: last.z + cos * on });
    return points;
  }

  #newestSampleTime(): number {
    let t = -Infinity;
    for (const track of this.tracks.values()) {
      const l = track.latest();
      if (l && l.t > t) t = l.t;
    }
    return t;
  }

  #track(id: string): PoseTrack {
    let t = this.tracks.get(id);
    if (!t) {
      t = new PoseTrack(this.opts.maxSamplesPerEntity);
      this.tracks.set(id, t);
    }
    return t;
  }
}
