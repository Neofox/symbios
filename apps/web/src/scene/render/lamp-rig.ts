import { Group, MathUtils, type Mesh, type Object3D, PointLight, Vector3 } from "three";
import type { Ground } from "../blocks/ground.ts";
import type { Lamp } from "./lamplight.ts";
import { SHADOW_LAYER } from "./terrain-lod.ts";

/**
 * Draws the lamps nearest the view with a fixed set of point lights. The lights always exist, dark
 * when no lamp has them: their number is compiled into every lit material, so a lamp that comes on
 * costs no compile in the middle of play.
 *
 * - **Under a roof** a lamp is drawn only with a shadow, so none ever shines out through a wall. The
 *   farther ones keep their glowing glass and light nothing.
 *   Its light hangs toward the middle of the room and over the lamp (`hung`), as the light of a room
 *   does that its walls throw back. A lantern stands on the floor: from there, light would leave the
 *   windows only upward. The fire in a stove is no such lamp: its light falls out of the door, on the
 *   floor and on whoever sits before it (`before`).
 * - **In the open** a lamp burns where it is. Beside a house it gets a shadow too, if a roofed lamp
 *   does not need it, so as not to shine in through the wall. Elsewhere it needs none.
 * - A shadow is six views of the blocks and the placed objects and creatures (LAMP_LAYER), never of
 *   trees and grass. It is drawn again only when one of those changes, or a creature in reach moves,
 *   and thirty times a second at most.
 */

/** Lights that cast a shadow, for lamps in and beside houses, and lights that do not. */
export const SHADED_LAMPS = 2;
export const OPEN_LAMPS = 4;

/** The layer of what stops a lamp's light besides the blocks: placed objects and creatures. */
export const LAMP_LAYER = 2;

/** The light's falloff with distance. */
const DECAY = 1.6;
/** The same for a room's lamp: less, as the walls throw light back. */
const ROOM_DECAY = 0.75;
/** A room's light hangs at most this share of its reach from the lamp, along the floor and over it. */
const HANGS = 0.25;
/** Past this share of its reach a lamp's light is too faint to notice. */
const STRONG = 0.8;
const SIDES = [[1, 0], [-1, 0], [0, 1], [0, -1]] as const;
/** A lamp keeps its light until another is nearer by this share. */
const KEEPS = 0.8;
/** Metres from a lamp within which a creature's shadow is large and quick. */
const CLOSE = 5;
/** Shares of full strength a second, coming on and going out. */
const FADE = 4;
/** Nothing this near a lamp shades it: its own frame and brim. */
const OWN_BODY = 0.35;
/** Milliseconds between shadows while something moves, while it moves far from the lamp, and of a creature that only breathes. */
const MOVING_MILLIS = 1000 / 30;
const FAR_MILLIS = 1000 / 10;
const BREATHING_MILLIS = 1000 / 8;

/** Lets `model`'s solid parts stop lamplight. */
export function shadesLamps(model: Object3D): void {
  model.traverse((o) => {
    if ((o as Mesh).isMesh && o.castShadow) o.layers.enable(LAMP_LAYER);
  });
}

interface Slot {
  readonly light: PointLight;
  readonly shaded: boolean;
  lamp: Lamp | undefined;
  wanted: boolean;
  level: number;
  /** Something its shadow shows has changed since it was drawn. */
  stale: boolean;
  drawnAt: number;
  /** The creatures its shadow was last drawn with: x, y, z and yaw each. */
  readonly poses: number[];
}

interface Place {
  /** The Ground this was asked of. */
  readonly ground: Ground;
  readonly at: Vector3;
  readonly roofed: boolean;
  /** Its light could shine into a room, or out of one. */
  readonly walls: boolean;
  readonly light: Vector3;
}

export interface LampView {
  readonly lamps: readonly Lamp[];
  /** What the camera looks at; the lamps nearest to it are drawn. */
  readonly focus: readonly [number, number, number];
  readonly ground: Ground | undefined;
  /** The roots of the creatures drawn. */
  readonly creatures: readonly Object3D[];
}

/** Whether a block stands over a place, however high. */
export function roofed(ground: Ground, at: Vector3): boolean {
  const top = ground.exterior(at.x, at.z);
  return top !== undefined && top.topY > at.y;
}

/**
 * Whether a lamp in the open at `at` reaches a room with more than its last faint light: a free cell at
 * its height with a roof over it and all round it, which the ground under the eaves has not.
 */
export function besideRoom(ground: Ground, at: Vector3, reach: number): boolean {
  const { blockMeters: bm } = ground.store.volume;
  const far = reach * STRONG, p = new Vector3(), q = new Vector3();
  for (let dx = -far; dx <= far; dx += bm) for (let dz = -far; dz <= far; dz += bm) {
    if (dx * dx + dz * dz > far * far) continue;
    p.set(at.x + dx, at.y, at.z + dz);
    if (!roofed(ground, p) || solidIn(ground, p)) continue;
    if (SIDES.every(([x, z]) => roofed(ground, q.set(p.x + x * bm, p.y, p.z + z * bm)))) return true;
  }
  return false;
}

function solidIn(ground: Ground, p: Vector3): boolean {
  const { origin, blockMeters: bm } = ground.store.volume;
  return ground.solidAt({ x: Math.floor((p.x - origin.x) / bm), y: Math.floor((p.y - origin.y) / bm), z: Math.floor((p.z - origin.z) / bm) });
}

/**
 * Where the light of a roofed lamp at `at` hangs: up as far as there is room, then half way between the
 * walls along z, and from there along x. Every step is through free cells under a roof, so an open
 * window, a doorway or the bend of a room never lead it outside.
 */
export function hung(ground: Ground, at: Vector3, reach: number): Vector3 {
  const { blockMeters: bm } = ground.store.volume;
  const most = Math.floor((reach * HANGS) / bm);
  const light = at.clone(), p = new Vector3();
  const free = (dx: number, dy: number, dz: number, limit: number): number => {
    let n = 0;
    while (n < limit) {
      p.set(light.x + dx * (n + 1) * bm, light.y + dy * (n + 1) * bm, light.z + dz * (n + 1) * bm);
      if (solidIn(ground, p) || !roofed(ground, p)) break;
      n++;
    }
    return n;
  };
  light.y += free(0, 1, 0, most) * bm;
  const between = (dx: number, dz: number) => MathUtils.clamp((free(dx, 0, dz, 2 * most) - free(-dx, 0, -dz, 2 * most)) / 2, -most, most) * bm;
  light.z += between(0, 1);
  light.x += between(1, 0);
  return light;
}

/** The place `metres` before a lamp at `at`, or its own where a block stands there. */
function outBefore(ground: Ground, { anchor }: Lamp, at: Vector3, metres: number): Vector3 {
  const light = anchor.getWorldDirection(new Vector3()).multiplyScalar(metres).add(at);
  return solidIn(ground, light) ? at : light;
}

/** Whether a lamp's model is drawn: a lamp in a hidden part, or of a hidden object, gives no light. */
function shown(lamp: Lamp): boolean {
  for (let o: Object3D | null = lamp.anchor; o; o = o.parent) if (!o.visible) return false;
  return true;
}

export class LampRig {
  readonly group = new Group();
  readonly #slots: Slot[] = [];
  /** Where each lamp is and whether a roof covers it, for the Ground it was asked of. */
  #places = new Map<Lamp, Place>();
  readonly #at = new Vector3();

  constructor(shadowTexels: number) {
    this.group.name = "lamps";
    for (let i = 0; i < SHADED_LAMPS + OPEN_LAMPS; i++) {
      const shaded = i < SHADED_LAMPS;
      const light = new PointLight(0xffffff, 0, 1, DECAY);
      light.name = `lamp_${shaded ? "shaded" : "open"}_${i}`;
      if (shaded) {
        light.castShadow = true;
        light.shadow.mapSize.set(shadowTexels, shadowTexels);
        light.shadow.camera.near = OWN_BODY;
        light.shadow.camera.layers.set(SHADOW_LAYER);
        light.shadow.camera.layers.enable(LAMP_LAYER);
        light.shadow.bias = -0.003;
        light.shadow.normalBias = 0.06;
        light.shadow.autoUpdate = false;
        // Drawn once from the start: a program with shadow maps needs them, whatever they hold.
        light.shadow.needsUpdate = true;
      }
      this.group.add(light);
      this.#slots.push({ light, shaded, lamp: undefined, wanted: false, level: 0, stale: false, drawnAt: -Infinity, poses: [] });
    }
  }

  /** A block or a placed object changed: the shadows in use are drawn again. */
  invalidate(): void {
    for (const s of this.#slots) if (s.shaded && s.lamp) s.stale = true;
  }

  /** Call once a frame, before rendering. Returns whether a lamp's shadow has to be drawn. */
  update({ lamps, focus, ground, creatures }: LampView, nowMillis: number, seconds: number): boolean {
    const near = this.#nearest(lamps, focus, ground);
    for (const s of this.#slots) s.wanted = s.lamp !== undefined && near.get(s.lamp) === s.shaded;
    for (const [lamp, shaded] of near) {
      if (this.#slots.some((s) => s.lamp === lamp)) continue;
      const free = this.#slots.find((s) => s.shaded === shaded && s.lamp === undefined);
      // None is free while the light of a farther lamp goes out. It is this one's as soon as it has.
      if (!free) continue;
      free.lamp = lamp;
      free.wanted = true;
      free.level = 0;
      if (shaded) free.light.shadow.needsUpdate = true;
    }
    let draw = false;
    for (const s of this.#slots) {
      this.#light(s, seconds);
      if (!s.shaded) continue;
      if (s.lamp && this.#stirred(s, creatures, nowMillis)) s.light.shadow.needsUpdate = true;
      if (s.stale && nowMillis - s.drawnAt >= MOVING_MILLIS) s.light.shadow.needsUpdate = true;
      if (!s.light.shadow.needsUpdate) continue;
      s.drawnAt = nowMillis;
      s.stale = false;
      draw = true;
    }
    return draw;
  }

  dispose(): void {
    for (const s of this.#slots) s.light.dispose();
  }

  /**
   * The burning lamps to draw, and whether each has a shadow. The shadows go to the nearest lamps under a
   * roof, then to the nearest beside one. The other lights go to the nearest lamps left in the open.
   */
  #nearest(lamps: readonly Lamp[], focus: readonly [number, number, number], ground: Ground | undefined): Map<Lamp, boolean> {
    const near = new Map<Lamp, boolean>();
    if (!ground) return near;
    const places = new Map<Lamp, Place>();
    const ranked: { lamp: Lamp; far: number; place: Place }[] = [];
    for (const lamp of lamps) {
      if (lamp.strength <= 0.001 || !shown(lamp)) continue;
      lamp.anchor.getWorldPosition(this.#at);
      let place = this.#places.get(lamp);
      if (!place || place.ground !== ground || !place.at.equals(this.#at)) {
        const at = this.#at.clone(), indoors = roofed(ground, at);
        place = { ground, at, roofed: indoors, walls: indoors || besideRoom(ground, at, lamp.distance), light: lamp.before !== undefined ? outBefore(ground, lamp, at, lamp.before) : indoors ? hung(ground, at, lamp.distance) : at };
      }
      places.set(lamp, place);
      const held = this.#slots.some((s) => s.lamp === lamp && s.wanted);
      ranked.push({ lamp, place, far: Math.hypot(place.at.x - focus[0], place.at.y - focus[1], place.at.z - focus[2]) * (held ? KEEPS : 1) });
    }
    this.#places = places;
    ranked.sort((a, b) => a.far - b.far);
    const inside = ranked.filter((r) => r.place.roofed), beside = ranked.filter((r) => !r.place.roofed && r.place.walls);
    for (const { lamp } of [...inside, ...beside].slice(0, SHADED_LAMPS)) near.set(lamp, true);
    for (const { lamp } of ranked.filter((r) => !r.place.roofed && !near.has(r.lamp)).slice(0, OPEN_LAMPS)) near.set(lamp, false);
    return near;
  }

  /** Puts a slot's light where its lamp is, as bright as it burns. */
  #light(s: Slot, seconds: number): void {
    const place = s.lamp && this.#places.get(s.lamp);
    // A roof built over a lamp puts out the light without a shadow at once.
    s.level = place?.roofed && !s.shaded ? 0 : MathUtils.clamp(s.level + (s.wanted ? FADE : -FADE) * seconds, 0, 1);
    if (s.lamp && !s.wanted && s.level === 0) s.lamp = undefined;
    if (!s.lamp) {
      s.light.intensity = 0;
      return;
    }
    if (place && !s.light.position.equals(place.light)) {
      s.light.position.copy(place.light);
      if (s.shaded) s.light.shadow.needsUpdate = true;
    }
    if (s.light.distance !== s.lamp.distance) {
      s.light.distance = s.lamp.distance;
      if (s.shaded) s.light.shadow.needsUpdate = true;
    }
    // A room's walls throw light back, so it falls off less with distance.
    if (place) s.light.decay = place.roofed ? ROOM_DECAY : DECAY;
    s.light.color.copy(s.lamp.color);
    s.light.intensity = s.lamp.intensity * s.lamp.strength * s.level;
  }

  /** Whether the creatures in a lamp's reach have to be drawn into its shadow again. */
  #stirred(s: Slot, creatures: readonly Object3D[], nowMillis: number): boolean {
    const reach = s.light.distance + 1;
    const now: number[] = [];
    let nearest = Infinity;
    for (const { position: p, rotation: r } of creatures) {
      const far = p.distanceTo(s.light.position);
      if (far >= reach) continue;
      nearest = Math.min(nearest, far);
      now.push(p.x, p.y, p.z, r.y);
    }
    const was = s.poses;
    const walked = now.length !== was.length || now.some((v, i) => Math.abs(v - was[i]!) > 0.004);
    if (!walked && now.length === 0) return false;
    if (nowMillis - s.drawnAt < (walked ? (nearest < CLOSE ? MOVING_MILLIS : FAR_MILLIS) : BREATHING_MILLIS)) return false;
    was.length = 0;
    was.push(...now);
    return true;
  }
}
