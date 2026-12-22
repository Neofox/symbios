import { type Camera, type Material, Matrix4, NoBlending, type OrthographicCamera, Vector3, Vector4 } from "three";
import type { Ground } from "../blocks/ground.ts";

/**
 * The see-through bubble (plan 6): while the creature is indoors and the camera is near, a round hole opens
 * round it in the roof and walls between it and the camera, wherever the camera looks and whether or not it
 * follows. The rest of the roof and walls stays drawn, so a house still looks like one. It is one rule for any
 * building, including one the creature builds itself, since nothing marks walls or roofs in the chunk meshes.
 *
 * It opens when the creature is enclosed: covered overhead, and closed on each side along ±x and ±z, either by
 * cover two blocks away or by a wall right beside it. Under a one-block eave, or on a ladder against an outer
 * wall, the outward side is open, so the roof stays drawn while the creature repairs it from outside. In a
 * doorway and on its step it opens while the house hides the creature, and once open it stays so outside too,
 * until nothing hides it. When the house itself goes (its roof is taken off, another world is loaded), the hole
 * and its light go in the same frame.
 *
 * What is cut is a cone about the line from the camera to the drawn body (a cylinder in the orthographic view),
 * so the hole is round on screen. Where it ends is set by the room, not by a plane at the creature: the largest
 * clear box of air round it (`Room`). A surface outside the room is cut when the sight line through it goes on
 * into the room, so it hides the room; the floor and the far and side walls are where a sight line leaves the
 * room, so they stay whole, also right against the creature. And since a cut sight line always reaches the
 * room's air, no hollow of a wall ever shows.
 *
 * The cut is cosmetic and drawn only: the view materials of the terrain (terrain-lod.ts) and of the doors and
 * windows fixed in it (see-through.ts) discard it, the shadow pass keeps it all, and a pick passes through what is
 * not drawn (`drawnHit`). Everything else, furniture included, is drawn whole or fades whole (see-through.ts).
 * What shows through the hole is lit a little more (materials.ts), so the creature reads at night.
 */
export interface SightBubble {
  /** Where the sight lines start: the eye with w = 1, or minus the view direction with w = 0 (orthographic). */
  readonly view: Vector4;
  /** The centre of the hole: the middle of the creature's drawn body, standing or lying. */
  readonly body: Point;
  /** Radius of the hole at the body, in metres: `RADIUS_METERS` once open, less while it eases. */
  readonly radius: number;
  /** What the hole looks into: the creature's room, and before it the house it is leaving, if that hides it. */
  readonly rooms: readonly [Room] | readonly [Room, Room];
}

/** A point in world metres; a three.js Vector3 is one. */
export interface Point {
  readonly x: number;
  readonly y: number;
  readonly z: number;
}

/** What the bubble opens on: where it stands, which says whether it is indoors, and where its body is drawn. */
export interface Subject {
  readonly feet: Point;
  readonly body: Point;
}

/** The clear air round the creature, in world metres: from its floor to its standing headroom, wall to wall. */
export interface Room {
  readonly min: Point;
  readonly max: Point;
  /** Whether it is under a roof (`enclosed`): only such a room is lit through the hole. */
  readonly indoors: boolean;
}

/** The hole's radius at the body: a standing creature is 2.1 m tall, a sleeping one 1.6 m long. */
export const RADIUS_METERS = 1.6;
/** The middle of a standing body over its feet, for a subject without one: an orbit target, or a model still loading. */
export const MIDDLE_METERS = 0.95;
/** The hole keeps still while the body stays this close to its centre, so breathing does not move its edge. */
const LEASH_METERS = 0.12;
/** The view height, in metres, up to which the hole matters. Beyond it the creature is a few pixels tall. */
export const NEAR_HEIGHT_METERS = 30;
/** Seconds the hole takes to open or close. */
const EASE_SECONDS = 0.2;
/** A creature stands with four blocks of headroom (internal/world/blocknav.go). */
const HEADROOM_BLOCKS = 4;
/** How far out the enclosure is probed, in blocks: past a one-block eave. */
const PROBE_BLOCKS = 2;
const SIDES = [[1, 0], [-1, 0], [0, 1], [0, -1]] as const;
/** How far from the creature's block its room reaches, in blocks: past the hole at any pitch but the lowest. */
const ROOM_BLOCKS = 8;
/** What belongs to a house round its room, in blocks: a wall and an eave. */
const HOUSE_BLOCKS = 2;
/** Where a house may hide the body, across and up from its middle as the camera sees it, in metres. */
const HIDDEN_AT = [[0, 0], [0, 0.6], [0, -0.5], [0.4, 0], [-0.4, 0]] as const;
/** The cut keeps this clear of the room's floor and walls, so their own faces count as outside it. */
const INSET_METERS = 0.02;
/** In the room, only what is nearer than the body's middle by this is in the way (a door the creature walks through). */
const NEARER_METERS = 0.1;
/** Behind the room, what is lit through the hole: its walls and the windows in them. */
const BEYOND_METERS = 0.7;
/** The light through the hole fades over this from its edge, so it draws no ring where no wall is cut (an open door). */
const FEATHER_METERS = 0.5;

/** The sight lines of `camera`, whose world matrix is up to date. */
export function viewFrom(camera: Camera, out = new Vector4()): Vector4 {
  const e = camera.matrixWorld.elements;
  // The camera looks along its −z column.
  return (camera as OrthographicCamera).isOrthographicCamera ? out.set(e[8]!, e[9]!, e[10]!, 0) : out.set(e[12]!, e[13]!, e[14]!, 1);
}

/**
 * Whether a target at `feet` is enclosed: a solid top (`ground.exterior`) lies above its standing head (feet + 4
 * blocks), and each side along ±x and ±z is closed. A side is closed by such a top two blocks away, or by a
 * wall right beside the target, solid from its feet to its headroom: a house needs no eaves.
 */
export function enclosed(ground: Ground, feet: Point): boolean {
  const { origin, blockMeters: bm } = ground.store.volume;
  const head = feet.y + HEADROOM_BLOCKS * bm;
  const covered = (x: number, z: number): boolean => {
    const top = ground.exterior(x, z)?.topY;
    return top !== undefined && top > head;
  };
  if (!covered(feet.x, feet.z)) return false;
  const cx = Math.floor((feet.x - origin.x) / bm), cy = Math.floor((feet.y - origin.y) / bm + 1e-6), cz = Math.floor((feet.z - origin.z) / bm);
  const wall = (dx: number, dz: number): boolean => {
    for (let y = cy; y < cy + HEADROOM_BLOCKS; y++) if (!ground.solidAt({ x: cx + dx, y, z: cz + dz })) return false;
    return true;
  };
  return SIDES.every(([dx, dz]) => covered(feet.x + dx * PROBE_BLOCKS * bm, feet.z + dz * PROBE_BLOCKS * bm) || wall(dx, dz));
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
    indoors: enclosed(ground, feet),
  };
}

/** A subject standing at `feet`. */
export function standing(feet: Point): Subject {
  return { feet, body: new Vector3(feet.x, feet.y + MIDDLE_METERS, feet.z) };
}

/** The fully open bubble on a subject, enclosed or not: what the manual toggle forces. */
export function bubbleAt(ground: Ground, at: Subject, view: Vector4): SightBubble {
  return { view: view.clone(), body: new Vector3(at.body.x, at.body.y, at.body.z), radius: RADIUS_METERS, rooms: [roomAt(ground, at.feet)] };
}

/**
 * The feet two blocks inside the house whose doorway or step the target stands on, if it does: a way in at
 * standing height, level or one block up, along ±x or ±z.
 */
export function insideDoor(ground: Ground, feet: Point): Point | undefined {
  const { origin, blockMeters: bm } = ground.store.volume;
  const cx = Math.floor((feet.x - origin.x) / bm), cy = Math.floor((feet.y - origin.y) / bm + 1e-6), cz = Math.floor((feet.z - origin.z) / bm);
  const clear = (dx: number, dz: number, floor: number): boolean => {
    for (let i = 1; i <= PROBE_BLOCKS; i++)
      for (let y = floor; y < floor + HEADROOM_BLOCKS; y++) if (ground.solidAt({ x: cx + dx * i, y, z: cz + dz * i })) return false;
    return true;
  };
  for (const [dx, dz] of SIDES) {
    if (!clear(dx, dz, cy) && !clear(dx, dz, cy + 1)) continue;
    const x = feet.x + dx * PROBE_BLOCKS * bm, z = feet.z + dz * PROBE_BLOCKS * bm;
    const inside = { x, y: ground.supportBelow(x, feet.y + bm, z)?.topY ?? feet.y, z };
    if (enclosed(ground, inside)) return inside;
  }
  return undefined;
}

/**
 * Whether the house round `house` (its room) hides a body from `view`: a line from the body to the camera
 * meets a solid block of its walls, roof or eaves, or crosses the room or the plane of its walls, so that a
 * door and a window on the way count too.
 */
export function hiddenByHouse(ground: Ground, house: Room, body: Point, view: Vector4): boolean {
  const { origin, blockMeters: bm, size } = ground.store.volume;
  const out = HOUSE_BLOCKS * bm;
  const top = origin.y + size.y * bm;
  // Any orthographic line leaves the volume within this.
  const far = size.y * bm * 8;
  const across = view.w === 1 ? [view.z - body.z, body.x - view.x] as const : [view.z, -view.x] as const;
  const wide = Math.hypot(...across) || 1;
  return HIDDEN_AT.some(([right, up]) => {
    const x = body.x + (across[0] / wide) * right, y = body.y + up, z = body.z + (across[1] / wide) * right;
    const [dx, ly, dz] = view.w === 1 ? [view.x - x, view.y - y, view.z - z] : [view.x * far, view.y * far, view.z * far];
    let from = 0, until = ly > 0 ? Math.min(1, (top - y) / ly) : 1;
    for (const [d, at, min, max] of [[dx, x, house.min.x, house.max.x], [dz, z, house.min.z, house.max.z]] as const) {
      const step = Math.abs(d) < 1e-9 ? 1e-9 : d;
      const a = (min - out - at) / step, b = (max + out - at) / step;
      from = Math.max(from, Math.min(a, b));
      until = Math.min(until, Math.max(a, b));
    }
    const { min, max } = house;
    const step = bm / 4 / Math.hypot(dx, ly, dz);
    for (let k = from; k <= until; k += step) {
      const px = x + dx * k, py = y + ly * k, pz = z + dz * k;
      if (px > min.x - bm && px < max.x + bm && py > min.y && py < max.y && pz > min.z - bm && pz < max.z + bm) return true;
      if (ground.solidAt({ x: Math.floor((px - origin.x) / bm), y: Math.floor((py - origin.y) / bm), z: Math.floor((pz - origin.z) / bm) })) return true;
    }
    return false;
  });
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
 * Whether the bubble leaves the surface at `point` undrawn. The shader (`BUBBLE_GLSL`) keeps this rule on the
 * same numbers; it only smooths the edge over a pixel.
 */
export function inBubble(s: SightBubble, point: Point): boolean {
  if (s.radius <= 0) return false;
  const { view: v, body } = s;
  const p = new Vector3(point.x, point.y, point.z);
  const eye = new Vector3(v.x, v.y, v.z);
  // The sight line through the point, and the axis to the body.
  const dir = p.clone().multiplyScalar(v.w).sub(eye).normalize();
  const axis = new Vector3(body.x, body.y, body.z).multiplyScalar(v.w).sub(eye).normalize();
  const toBody = new Vector3(body.x - p.x, body.y - p.y, body.z - p.z);
  // Where that sight line passes the body, so the hole is as wide on screen at every depth.
  const nearer = toBody.dot(axis);
  if (dir.clone().multiplyScalar(nearer / dir.dot(axis)).sub(toBody).length() >= s.radius) return false;
  return s.rooms.some((room) => {
    const { min, max } = inset(room);
    // The stretch of the sight line, from the point on, that lies in the room.
    let enter = -Infinity, leave = Infinity;
    for (const k of ["x", "y", "z"] as const) {
      const d = Math.abs(dir[k]) < 1e-6 ? 1e-6 : dir[k];
      const a = (min[k] - p[k]) / d, b = (max[k] - p[k]) / d;
      enter = Math.max(enter, Math.min(a, b));
      leave = Math.min(leave, Math.max(a, b));
    }
    return leave > Math.max(enter, 0) && (enter > 0 || nearer > NEARER_METERS);
  });
}

function inset({ min, max }: Room): Pick<Room, "min" | "max"> {
  return {
    min: { x: min.x + INSET_METERS, y: min.y + INSET_METERS, z: min.z + INSET_METERS },
    max: { x: max.x - INSET_METERS, y: max.y, z: max.z - INSET_METERS },
  };
}

/** The nearest of `hits` (nearest first) that the bubble leaves drawn: a pick passes through the hole. */
export function drawnHit<H extends { readonly point: Point }>(hits: readonly H[], s: SightBubble | undefined): H | undefined {
  return s === undefined ? hits[0] : hits.find((h) => !inBubble(s, h.point));
}

/**
 * The bubble as every voxel program reads it, shared like `sceneUniforms`. uBubble: the body in view space and
 * the radius (0 for none); the unit axis to it in view space; the inset corners of the first room, then of the
 * second. w of a room's first corner is 1 when there is one, w of its second is 1 when it is indoors.
 * uBubbleWorld: from view space to world space.
 */
export const bubbleUniforms = {
  uBubble: { value: Array.from({ length: 6 }, () => new Vector4(0, 0, 0, 0)) },
  uBubbleWorld: { value: new Matrix4() },
};

/** Writes `s` (or no bubble), drawn by `camera`, into the uniforms: compiles nothing. */
export function writeBubble(s: SightBubble | undefined, camera: Camera): void {
  const v = bubbleUniforms.uBubble.value;
  v[0]!.w = 0;
  if (s === undefined) return;
  bubbleUniforms.uBubbleWorld.value.copy(camera.matrixWorld);
  const body = new Vector3(s.body.x, s.body.y, s.body.z).applyMatrix4(new Matrix4().copy(camera.matrixWorld).invert());
  v[0]!.set(body.x, body.y, body.z, s.radius);
  if (s.view.w === 1) body.normalize();
  else body.set(0, 0, -1);
  v[1]!.set(body.x, body.y, body.z, 0);
  v[4]!.w = 0;
  s.rooms.forEach((room, i) => {
    const { min, max } = inset(room);
    v[2 + 2 * i]!.set(min.x, min.y, min.z, 1);
    v[3 + 2 * i]!.set(max.x, max.y, max.z, room.indoors ? 1 : 0);
  });
}

/**
 * `inBubble` in GLSL, for a fragment at `at` in view space: `bubbleCut` is how much of it is cut, 0 or 1 but
 * for the pixel on the edge, and `bubbleLift` how far the hole is open on it when it is seen through the hole
 * into a room under a roof. Most fragments are outside the hole and only pay for `bubbleInside`: the rooms are
 * tried within it, and up to two pixels round it, where the derivatives still hold for the edge.
 */
export const BUBBLE_GLSL = `uniform vec4 uBubble[6];
uniform mat4 uBubbleWorld;
vec3 bubbleDir(vec3 at) {
  return isOrthographic ? vec3(0.0, 0.0, -1.0) : normalize(at);
}
float bubbleInside(vec3 at, vec3 dir) {
  vec3 toBody = uBubble[0].xyz - at;
  return uBubble[0].w - length(dir * (dot(toBody, uBubble[1].xyz) / dot(dir, uBubble[1].xyz)) - toBody);
}
vec2 bubbleSpan(vec3 p, vec3 dir, vec3 low, vec3 high) {
  vec3 d = mix(dir, vec3(1e-6), lessThan(abs(dir), vec3(1e-6)));
  vec3 a = (low - p) / d;
  vec3 b = (high - p) / d;
  vec3 enter = min(a, b);
  vec3 leave = max(a, b);
  return vec2(max(enter.x, max(enter.y, enter.z)), min(leave.x, min(leave.y, leave.z)));
}
float bubbleHides(vec2 span, float nearer) {
  float ahead = span.y - max(span.x, 0.0);
  float edge = clamp(ahead / max(fwidth(ahead), 1e-5), 0.0, 1.0);
  return span.x > 0.0 || nearer > ${NEARER_METERS.toFixed(3)} ? edge : 0.0;
}
float bubbleCut(vec3 at) {
  if (uBubble[0].w <= 0.0) return 0.0;
  vec3 dir = bubbleDir(at);
  float inside = bubbleInside(at, dir);
  float pixel = max(fwidth(inside), 1e-5);
  if (inside < -2.0 * pixel) return 0.0;
  float nearer = dot(uBubble[0].xyz - at, uBubble[1].xyz);
  vec3 p = (uBubbleWorld * vec4(at, 1.0)).xyz;
  dir = mat3(uBubbleWorld) * dir;
  float hides = bubbleHides(bubbleSpan(p, dir, uBubble[2].xyz, uBubble[3].xyz), nearer);
  if (uBubble[4].w > 0.0) hides = max(hides, bubbleHides(bubbleSpan(p, dir, uBubble[4].xyz, uBubble[5].xyz), nearer));
  return min(clamp(inside / pixel + 0.5, 0.0, 1.0), hides);
}
float bubbleWithin(vec2 span) {
  return span.x < min(span.y, 0.0) && span.y > -${BEYOND_METERS.toFixed(3)} ? 1.0 : 0.0;
}
float bubbleLift(vec3 at) {
  if (uBubble[0].w <= 0.0) return 0.0;
  vec3 dir = bubbleDir(at);
  float inside = bubbleInside(at, dir);
  if (inside <= 0.0) return 0.0;
  vec3 p = (uBubbleWorld * vec4(at, 1.0)).xyz;
  dir = mat3(uBubbleWorld) * dir;
  float within = uBubble[3].w * bubbleWithin(bubbleSpan(p, dir, uBubble[2].xyz, uBubble[3].xyz));
  if (uBubble[4].w > 0.0) within = max(within, uBubble[5].w * bubbleWithin(bubbleSpan(p, dir, uBubble[4].xyz, uBubble[5].xyz)));
  return within * smoothstep(0.0, ${FEATHER_METERS.toFixed(3)}, inside) * uBubble[0].w / ${RADIUS_METERS.toFixed(3)};
}`;

/**
 * Lets `m` cover part of a pixel by its alpha, through the renderer's multisampling, while it stays an opaque
 * material: no sorting, no blending, and it still writes depth. The canvas itself is opaque (island-scene.ts).
 */
export function coverByAlpha<M extends Material>(m: M): M {
  m.alphaToCoverage = true;
  m.blending = NoBlending;
  return m;
}

/**
 * A copy of the voxel material `base` that the bubble cuts: `base`'s own shader, which holds `BUBBLE_GLSL`,
 * then a discard of what is cut. Only the view pass runs it: the shadow pass draws three's depth material, so
 * what is cut still casts its shadow.
 */
export function bubbledMaterial<M extends Material>(base: M): M {
  const m = coverByAlpha(base.clone() as M);
  m.name = `${base.name}_bubbled`;
  m.customProgramCacheKey = () => `${base.customProgramCacheKey()}_bubble`;
  m.onBeforeCompile = (shader, renderer) => {
    base.onBeforeCompile(shader, renderer);
    shader.fragmentShader = shader.fragmentShader
      .replace("#include <clipping_planes_fragment>", "#include <clipping_planes_fragment>\nfloat bubbleWhole = 1.0 - bubbleCut(-vViewPosition);\nif (bubbleWhole <= 0.0) discard;")
      .replace("#include <opaque_fragment>", "#include <opaque_fragment>\ngl_FragColor.a = bubbleWhole;");
  };
  return m;
}

/**
 * The `c` toggle's state: `auto` opens the bubble while the creature is indoors and the camera near; `forced`
 * opens it wherever the creature is, or on the orbit target when no creature is on screen; `cleared` never
 * does. A string union, not an enum (erasable TypeScript).
 */
export type BubbleMode = "auto" | "forced" | "cleared";

/** What a bubble looks into, and the house among it: an enclosed cell inside it, and the room round that cell. */
interface Look {
  readonly rooms: SightBubble["rooms"];
  readonly feet: Point;
  readonly house: Room;
}

/** Chooses the bubble drawn each frame, eases it open and closed, and turns the manual toggle into a mode. */
export class BubbleControl {
  mode: BubbleMode = "auto";
  #open = false;
  /** Whether the body it is open on is on screen. */
  #shown = false;
  /** 0 closed, 1 fully open. */
  #opened = 0;
  /** The bubble it last opened, which closes in its place, and the enclosed cell of the house it looked into. */
  #last: SightBubble | undefined;
  #lastHouse: Point | undefined;
  /**
   * What the automatic rule opens on the creature, in every mode; undefined when it opens nothing. Its house is
   * remembered until it no longer hides the creature.
   */
  #auto: Look | undefined;
  /** Whether that automatic bubble would be on screen. */
  #autoShown = false;
  readonly #centre = new Vector3();
  /** Rooms measured on this verified store, by block: only a few last ones. */
  readonly #rooms = new Map<string, Room>();
  #store: Ground["store"] | undefined;

  /** Whether the bubble is open or opening on screen. While it closes this is already false. */
  get open(): boolean {
    return this.#open && this.#shown;
  }

  /**
   * The bubble to draw after `dt` seconds: on `creature`, wherever `camera` looks, or on `orbit` (the feet of
   * the orbit target) when forced without a creature on screen. `height` is the view height in metres.
   * Without a verified ground there is none at once, nor when the house it looked into is gone.
   */
  update(ground: Ground | undefined, creature: Subject | undefined, orbit: Point, camera: Camera, height: number, dt: number): SightBubble | undefined {
    if (ground === undefined) return this.#forget();
    const gone = ground.store !== this.#store && this.#follow(ground);
    const view = viewFrom(camera);
    const look = creature && this.#look(ground, creature, view, this.#auto);
    this.#auto = height <= NEAR_HEIGHT_METERS ? look : undefined;
    const seen = creature !== undefined && onScreen(creature.body, camera);
    this.#autoShown = this.#auto !== undefined && seen;
    let at = creature;
    let on = this.mode === "auto" ? this.#auto : undefined;
    let rooms = on?.rooms;
    if (this.mode === "forced") {
      at = seen ? creature! : standing(orbit);
      on = seen ? look : this.#look(ground, at, view);
      rooms = on?.rooms ?? [this.#roomAt(ground, at.feet)];
    }
    this.#open = rooms !== undefined;
    this.#shown = at !== undefined && onScreen(at.body, camera);
    if (at !== undefined && rooms !== undefined) {
      const { x, y, z } = at.body;
      const away = Math.hypot(x - this.#centre.x, y - this.#centre.y, z - this.#centre.z);
      if (this.#opened === 0) this.#centre.set(x, y, z);
      else if (away > LEASH_METERS) this.#centre.lerp(at.body as Vector3, 1 - LEASH_METERS / away);
      this.#last = { view, body: this.#centre.clone(), radius: RADIUS_METERS, rooms };
      this.#lastHouse = on?.feet;
    } else if (gone) this.#opened = 0;
    // Sums of frame times fall a rounding short of a whole ease.
    const next = this.#opened + ((this.#open ? 1 : -1) * Math.max(0, dt)) / EASE_SECONDS;
    this.#opened = next > 1 - 1e-6 ? 1 : next < 1e-6 ? 0 : next;
    if (this.#opened === 0) this.#last = this.#lastHouse = undefined;
    if (this.#last === undefined) return undefined;
    const k = this.#opened;
    return { ...this.#last, view, radius: RADIUS_METERS * k * k * (3 - 2 * k) };
  }

  /**
   * The manual toggle: closes a bubble open on screen, and opens one where there is none. It returns to `auto`
   * whenever the automatic rule already gives what the press asks for, so no press switches that rule off for good.
   */
  toggle(): void {
    if (this.open) this.mode = this.#autoShown ? "cleared" : "auto";
    else this.mode = this.#autoShown ? "auto" : "forced";
  }

  #forget(): undefined {
    this.#open = this.#autoShown = false;
    this.#opened = 0;
    this.#store = this.#auto = this.#last = this.#lastHouse = undefined;
  }

  /**
   * Takes another verified store. The house it remembers is measured again, or forgotten when its cell is no
   * longer enclosed or the store is of another epoch. Returns whether the bubble drawn last has lost its house.
   */
  #follow(ground: Ground): boolean {
    const restarted = this.#store !== undefined && this.#store.epoch !== ground.store.epoch;
    this.#store = ground.store;
    this.#rooms.clear();
    const stands = (feet: Point): boolean => !restarted && enclosed(ground, feet);
    if (this.#auto) this.#auto = stands(this.#auto.feet) ? { ...this.#auto, house: this.#roomAt(ground, this.#auto.feet) } : undefined;
    return this.#lastHouse !== undefined && !stands(this.#lastHouse);
  }

  /**
   * What a bubble on `at` looks into by the automatic rule, if it opens: indoors the target's own room, else that
   * and the house that hides it, which is `held`'s or the one whose doorway or step it stands on.
   */
  #look(ground: Ground, at: Subject, view: Vector4, held?: Look): Look | undefined {
    const cell = ({ x, y, z }: Point): Point => ({ x, y, z });
    if (enclosed(ground, at.feet)) {
      const house = this.#roomAt(ground, at.feet);
      return { rooms: [house], feet: cell(at.feet), house };
    }
    const feet = held?.feet ?? insideDoor(ground, at.feet);
    if (feet === undefined) return undefined;
    const house = held?.house ?? this.#roomAt(ground, feet);
    return hiddenByHouse(ground, house, at.body, view) ? { rooms: [this.#roomAt(ground, at.feet), house], feet: cell(feet), house } : undefined;
  }

  #roomAt(ground: Ground, feet: Point): Room {
    const { origin, blockMeters: bm } = ground.store.volume;
    const key = `${Math.floor((feet.x - origin.x) / bm)},${feet.y},${Math.floor((feet.z - origin.z) / bm)}`;
    if (this.#rooms.size > 8) this.#rooms.clear();
    let room = this.#rooms.get(key);
    if (room === undefined) this.#rooms.set(key, (room = roomAt(ground, feet)));
    return room;
  }
}

function onScreen(point: Point, camera: Camera): boolean {
  const p = new Vector3(point.x, point.y, point.z).project(camera);
  return Math.abs(p.x) <= 1 && Math.abs(p.y) <= 1 && Math.abs(p.z) <= 1;
}
