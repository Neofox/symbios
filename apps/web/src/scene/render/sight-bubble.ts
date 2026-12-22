import { type Camera, type Material, type OrthographicCamera, Vector3, Vector4 } from "three";
import type { Ground } from "../blocks/ground.ts";
import { DITHER_GLSL } from "./follow-occlusion.ts";

/**
 * The see-through bubble (plan 6): while the followed creature, or the orbit target once the camera is
 * close, is enclosed by blocks, a round, soft-edged hole centred on it opens in whatever stands between it
 * and the camera. The roof and the walls outside the hole stay drawn, so a house still looks like one. It is
 * one rule for any building, including one the creature builds itself, since nothing marks walls or roofs in
 * the chunk meshes.
 *
 * Enclosed means covered overhead in the target's column and in the four columns two blocks away along
 * ±x and ±z. Under a one-block eave, or on a ladder against an outer wall, the outward column is open, so
 * the roof stays drawn while the creature repairs it from outside.
 *
 * What is cut is a cone about the line from the camera to the creature (a cylinder in the orthographic
 * view), so the hole is round on screen. Where it ends is set by the room, not by a plane at the creature:
 * the largest clear box of air round it (`Room`). A surface outside the room is cut when the sight line
 * through it goes on into the room, so it hides the room; the floor and the far and side walls are where a
 * sight line leaves the room, so they stay whole, also right against the creature. And since a cut sight
 * line always reaches the room's air, no hollow of a wall ever shows. Furniture in the room is cut only when
 * it stands on the line to the body (entities.ts), so the bed a creature
 * sleeps in or beside, lower than that line, stays whole.
 *
 * The cut is cosmetic and drawn only: the view materials of the terrain (terrain-lod.ts) and of the
 * entities in the way (entities.ts, never a creature) discard it, the shadow pass keeps
 * it all, and a pick passes through what is not drawn (`drawnHit`).
 */
export interface SightBubble {
  /** Where the sight lines start: the eye with w = 1, or minus the view direction with w = 0 (orthographic). */
  readonly view: Vector4;
  /** The middle of the creature's body, standing or lying: the centre of the hole. */
  readonly body: Point;
  /** Outer radius of the hole at the body, in metres: `RADIUS_METERS` once open, less while it eases. */
  readonly radius: number;
  readonly room: Room;
}

/** A point in world metres; a three.js Vector3 is one. */
export interface Point {
  readonly x: number;
  readonly y: number;
  readonly z: number;
}

/** The clear air round the creature, in world metres: from its floor to its standing headroom, wall to wall. */
export interface Room {
  readonly min: Point;
  readonly max: Point;
}

/** The hole's outer radius at the body: a standing creature is 2.1 m tall, a sleeping one 1.6 m long. */
export const RADIUS_METERS = 1.6;
/** The rim, inside the radius, over which the hole dithers from open to whole. */
export const RIM_METERS = 0.35;
/** The body's middle over the feet, standing (2.1 m tall) and lying (1.7 m, its head up); the follow camera aims there. */
const MIDDLE_METERS = 0.9;
/** Seconds the hole takes to open or close. */
const EASE_SECONDS = 0.2;
/** A creature stands with four blocks of headroom (internal/world/blocknav.go). */
const HEADROOM_BLOCKS = 4;
/** How far out the enclosure is probed, in blocks: past a one-block eave. */
const PROBE_BLOCKS = 2;
const PROBES = [[0, 0], [1, 0], [-1, 0], [0, 1], [0, -1]] as const;
/** How far from the creature's block its room reaches, in blocks: past the hole at any pitch but the lowest. */
const ROOM_BLOCKS = 8;
/** The cut keeps this clear of the room's floor and walls, so their own faces count as outside it. */
const INSET_METERS = 0.02;
/** In the room, only what is nearer than the body's middle by this is in the way. */
const NEARER_METERS = 0.1;

/** The sight lines of `camera`, whose world matrix is up to date. */
export function viewFrom(camera: Camera, out = new Vector4()): Vector4 {
  const e = camera.matrixWorld.elements;
  // The camera looks along its −z column.
  return (camera as OrthographicCamera).isOrthographicCamera ? out.set(e[8]!, e[9]!, e[10]!, 0) : out.set(e[12]!, e[13]!, e[14]!, 1);
}

/**
 * Whether a target at `feet` is enclosed: the highest solid top (`ground.exterior`) is above its standing
 * head (feet + 4 blocks) in its own column and in the four columns two blocks away along ±x and ±z.
 */
export function enclosed(ground: Ground, feet: Point): boolean {
  const head = feet.y + HEADROOM_BLOCKS * ground.store.volume.blockMeters;
  const reach = PROBE_BLOCKS * ground.store.volume.blockMeters;
  return PROBES.every(([dx, dz]) => {
    const top = ground.exterior(feet.x + dx * reach, feet.z + dz * reach)?.topY;
    return top !== undefined && top > head;
  });
}

/**
 * The room of a target at `feet`: the largest rectangle of columns that are clear from its floor to its
 * headroom, holding its own column and at most `ROOM_BLOCKS` from it. The largest one is the room itself:
 * a doorway in line with the creature would only give a narrow strip.
 */
export function roomAt(ground: Ground, feet: Point): Room {
  const { origin, blockMeters: bm } = ground.store.volume;
  const cx = Math.floor((feet.x - origin.x) / bm);
  const cz = Math.floor((feet.z - origin.z) / bm);
  // On a bed or a stool the floor is a block or so below the feet; on a ladder it is the feet.
  const support = ground.supportBelow(feet.x, feet.y, feet.z)?.topY;
  const floor = support !== undefined && feet.y - support <= 2 * bm ? support : feet.y;
  const low = Math.floor((floor - origin.y) / bm + 1e-6);
  const high = Math.ceil((feet.y - origin.y) / bm - 1e-6) + HEADROOM_BLOCKS;
  const R = ROOM_BLOCKS;
  const n = 2 * R + 1;
  // Blocked columns, summed over the rectangle from the corner, so a rectangle is clear when four sums cancel.
  const sums = new Int32Array((n + 1) * (n + 1));
  for (let j = 0; j < n; j++)
    for (let i = 0; i < n; i++) {
      let blocked = 0;
      if (i !== R || j !== R) for (let y = low; y < high && blocked === 0; y++) if (ground.solidAt({ x: cx + i - R, y, z: cz + j - R })) blocked = 1;
      sums[(j + 1) * (n + 1) + i + 1] = blocked + sums[j * (n + 1) + i + 1]! + sums[(j + 1) * (n + 1) + i]! - sums[j * (n + 1) + i]!;
    }
  let best = [R, R, R, R];
  let area = 0;
  for (let z0 = 0; z0 <= R; z0++)
    for (let z1 = R; z1 < n; z1++)
      for (let x0 = 0; x0 <= R; x0++)
        for (let x1 = R; x1 < n; x1++) {
          const a = (x1 - x0 + 1) * (z1 - z0 + 1);
          if (a <= area) continue;
          const blocked = sums[(z1 + 1) * (n + 1) + x1 + 1]! - sums[z0 * (n + 1) + x1 + 1]! - sums[(z1 + 1) * (n + 1) + x0]! + sums[z0 * (n + 1) + x0]!;
          if (blocked > 0) break; // and so is every wider one
          area = a;
          best = [x0, x1, z0, z1];
        }
  const [x0, x1, z0, z1] = best as [number, number, number, number];
  return {
    min: { x: origin.x + (cx - R + x0) * bm, y: floor, z: origin.z + (cz - R + z0) * bm },
    max: { x: origin.x + (cx - R + x1 + 1) * bm, y: feet.y + HEADROOM_BLOCKS * bm, z: origin.z + (cz - R + z1 + 1) * bm },
  };
}

/** The fully open bubble on a target at `feet`, enclosed or not: what the manual toggle forces. */
export function bubbleAt(ground: Ground, feet: Point, view: Vector4): SightBubble {
  return { view: view.clone(), body: new Vector3(feet.x, feet.y + MIDDLE_METERS, feet.z), radius: RADIUS_METERS, room: roomAt(ground, feet) };
}

/**
 * The feet of an orbit target, written into `out` (which may be `target`). A pan keeps the target's height,
 * so it may end up inside terrain:
 * - in air, it stands on the support below it, as a creature would;
 * - inside a solid block, it stands on the top of its column, so a hillside is never cut open around it;
 * - without either (off the volume), it is kept as it is.
 */
export function orbitFeet<P extends { x: number; y: number; z: number }>(ground: Ground, target: Point, out: P): P {
  const { origin, blockMeters: bm } = ground.store.volume;
  const { x, y, z } = target;
  const cell = { x: Math.floor((x - origin.x) / bm), y: Math.floor((y - origin.y) / bm), z: Math.floor((z - origin.z) / bm) };
  const top = (ground.solidAt(cell) ? ground.exterior(x, z) : ground.supportBelow(x, y, z))?.topY;
  out.x = x;
  out.y = top ?? y;
  out.z = z;
  return out;
}

/**
 * How much of the surface at `point` the bubble cuts: 1 in the open hole, 0 where it is whole, and between
 * on the rim. The shader (`CUT_GLSL`) is this rule, line for line, on the same numbers.
 */
export function cutAmount(s: SightBubble, point: Point): number {
  if (s.radius <= 0) return 0;
  const { view: v, body } = s;
  const p = new Vector3(point.x, point.y, point.z);
  const eye = new Vector3(v.x, v.y, v.z);
  // The sight line through the point, and the axis to the body.
  const dir = p.clone().multiplyScalar(v.w).sub(eye).normalize();
  const axis = new Vector3(body.x, body.y, body.z).multiplyScalar(v.w).sub(eye).normalize();
  const toBody = new Vector3(body.x - p.x, body.y - p.y, body.z - p.z);
  // Where that sight line passes the body, so the hole is as wide on screen at every depth.
  const nearer = toBody.dot(axis);
  const lateral = dir.clone().multiplyScalar(nearer / dir.dot(axis)).sub(toBody).length();
  const amount = Math.min(1, Math.max(0, (1 - lateral / s.radius) / RIM));
  if (amount <= 0) return 0;
  const { min, max } = inset(s.room);
  // The stretch of the sight line, from the point on, that lies in the room.
  let enter = -Infinity, leave = Infinity;
  for (const k of ["x", "y", "z"] as const) {
    const d = Math.abs(dir[k]) < 1e-6 ? 1e-6 : dir[k];
    const a = (min[k] - p[k]) / d, b = (max[k] - p[k]) / d;
    enter = Math.max(enter, Math.min(a, b));
    leave = Math.min(leave, Math.max(a, b));
  }
  if (leave <= Math.max(enter, 0)) return 0;
  return enter > 0 || nearer > NEARER_METERS ? amount : 0;
}

/** The rim as a share of the radius. */
const RIM = RIM_METERS / RADIUS_METERS;

function inset({ min, max }: Room): Room {
  return {
    min: { x: min.x + INSET_METERS, y: min.y + INSET_METERS, z: min.z + INSET_METERS },
    max: { x: max.x - INSET_METERS, y: max.y, z: max.z - INSET_METERS },
  };
}

/** `cutAmount` in GLSL. uBubble: the view; the body and radius; the inset room's corners. */
const CUT_GLSL = `uniform vec4 uBubble[4];
varying vec3 vBubbleWorld;
float bubbleCut(vec3 p) {
  const float RIM = ${RIM};
  vec4 view = uBubble[0];
  vec3 body = uBubble[1].xyz;
  float radius = uBubble[1].w;
  if (radius <= 0.0) return 0.0;
  vec3 dir = normalize(p * view.w - view.xyz);
  vec3 axis = normalize(body * view.w - view.xyz);
  float nearer = dot(body - p, axis);
  float lateral = length(dir * (nearer / dot(dir, axis)) - (body - p));
  float amount = clamp((1.0 - lateral / radius) / RIM, 0.0, 1.0);
  if (amount <= 0.0) return 0.0;
  vec3 d = mix(dir, vec3(1e-6), lessThan(abs(dir), vec3(1e-6)));
  vec3 a = (uBubble[2].xyz - p) / d;
  vec3 b = (uBubble[3].xyz - p) / d;
  vec3 near = min(a, b);
  vec3 far = max(a, b);
  float enter = max(near.x, max(near.y, near.z));
  float leave = min(far.x, min(far.y, far.z));
  if (leave <= max(enter, 0.0)) return 0.0;
  return enter > 0.0 || nearer > ${NEARER_METERS.toFixed(3)} ? amount : 0.0;
}`;

/** Whether the bubble leaves `point` undrawn, for a pick: the rim counts as open up to its middle. */
export function inBubble(s: SightBubble, point: Point): boolean {
  return cutAmount(s, point) >= 0.5;
}

/** The nearest of `hits` (nearest first) that the bubble leaves drawn: a pick passes through the hole. */
export function drawnHit<H extends { readonly point: Point }>(hits: readonly H[], s: SightBubble | undefined): H | undefined {
  return s === undefined ? hits[0] : hits.find((h) => !inBubble(s, h.point));
}

/** The bubble as a shader reads it (`CUT_GLSL`), with radius 0 for none. Shared by every program it cuts. */
export interface BubbleUniform {
  readonly value: readonly [Vector4, Vector4, Vector4, Vector4];
}

export function bubbleUniform(): BubbleUniform {
  return { value: [new Vector4(), new Vector4(0, 0, 0, 0), new Vector4(), new Vector4()] };
}

/** Writes `s` (or no bubble) into the uniform: compiles nothing. */
export function writeBubble(u: BubbleUniform, s: SightBubble | undefined): void {
  const [view, body, min, max] = u.value;
  if (s === undefined) {
    body.w = 0;
    return;
  }
  const room = inset(s.room);
  view.copy(s.view);
  body.set(s.body.x, s.body.y, s.body.z, s.radius);
  min.set(room.min.x, room.min.y, room.min.z, 0);
  max.set(room.max.x, room.max.y, room.max.z, 0);
}

/**
 * A copy of `base` that the bubble in `u` cuts: `base`'s own shader, then a discard of what `cutAmount`
 * cuts, dithered on the rim, so the material stays opaque. Only the view pass runs it: the shadow pass
 * draws three's depth material, so what is cut still casts its shadow.
 */
export function bubbledMaterial<M extends Material>(base: M, u: BubbleUniform): M {
  const m = base.clone() as M;
  m.name = `${base.name}_bubbled`;
  m.customProgramCacheKey = () => `${base.customProgramCacheKey()}_bubble`;
  m.onBeforeCompile = (shader, renderer) => {
    base.onBeforeCompile(shader, renderer);
    shader.uniforms.uBubble = u;
    shader.vertexShader = shader.vertexShader
      .replace("#include <common>", "#include <common>\nvarying vec3 vBubbleWorld;")
      .replace("#include <project_vertex>", "#include <project_vertex>\nvBubbleWorld = (modelMatrix * vec4(transformed, 1.0)).xyz;");
    shader.fragmentShader = shader.fragmentShader
      .replace("#include <common>", `#include <common>\n${DITHER_GLSL}\n${CUT_GLSL}`)
      .replace("#include <clipping_planes_fragment>", "#include <clipping_planes_fragment>\nif (ditherThreshold() < bubbleCut(vBubbleWorld)) discard;");
  };
  return m;
}

/**
 * The `c` toggle's state: `auto` opens the bubble while the target is enclosed; `forced` opens it wherever
 * the target is; `cleared` never does. A string union, not an enum (erasable TypeScript).
 */
export type BubbleMode = "auto" | "forced" | "cleared";

/** Chooses the bubble drawn each frame, eases it open and closed, and turns the manual toggle into a mode. */
export class BubbleControl {
  mode: BubbleMode = "auto";
  #open = false;
  /** 0 closed, 1 fully open. */
  #opened = 0;
  /** The bubble it last opened, which closes in its place. */
  #last: SightBubble | undefined;
  /** The room is measured again only for another block or another verified store. */
  #room: { store: Ground["store"]; key: string; room: Room } | undefined;

  /** Whether the bubble is open or opening. While it closes this is already false. */
  get open(): boolean {
    return this.#open;
  }

  /**
   * The bubble to draw after `dt` seconds, seen from `view`: in `auto`, at `focus` (the followed creature's
   * feet, or the close orbit target's), when enclosed; when `forced`, at `focus`, or at `centre` (the orbit
   * target's feet) without one; when `cleared`, none. Without a verified ground there is none at once.
   */
  update(ground: Ground | undefined, focus: Point | undefined, centre: Point | undefined, view: Vector4, dt: number): SightBubble | undefined {
    const at = this.mode === "forced" ? (focus ?? centre) : focus;
    this.#open = ground !== undefined && at !== undefined && this.mode !== "cleared" && (this.mode === "forced" || enclosed(ground, at));
    if (ground === undefined) this.#opened = 0;
    else {
      // Sums of frame times fall a rounding short of a whole ease.
      const next = this.#opened + ((this.#open ? 1 : -1) * Math.max(0, dt)) / EASE_SECONDS;
      this.#opened = next > 1 - 1e-6 ? 1 : next < 1e-6 ? 0 : next;
    }
    if (this.#open) this.#last = { view, body: new Vector3(at!.x, at!.y + MIDDLE_METERS, at!.z), radius: RADIUS_METERS, room: this.#roomAt(ground!, at!) };
    if (this.#opened === 0 || this.#last === undefined) return (this.#last = undefined);
    const k = this.#opened;
    return { ...this.#last, view: view.clone(), radius: RADIUS_METERS * k * k * (3 - 2 * k) };
  }

  /** The manual toggle: closes an open bubble, enclosed or not, and forces one where none is open. */
  toggle(): void {
    this.mode = this.#open ? "cleared" : "forced";
  }

  #roomAt(ground: Ground, feet: Point): Room {
    const { origin, blockMeters: bm } = ground.store.volume;
    const key = `${Math.floor((feet.x - origin.x) / bm)},${feet.y},${Math.floor((feet.z - origin.z) / bm)}`;
    if (this.#room?.store !== ground.store || this.#room.key !== key) this.#room = { store: ground.store, key, room: roomAt(ground, feet) };
    return this.#room.room;
  }
}
