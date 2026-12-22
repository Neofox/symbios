import { Group, MathUtils, type Mesh, type Object3D, PointLight, Vector3 } from "three";
import type { Ground } from "../blocks/ground.ts";
import type { Lamp } from "./lamplight.ts";
import { SHADOW_LAYER } from "./terrain-lod.ts";

/**
 * Draws the lamps nearest the view with a fixed set of point lights. The lights always exist, dark
 * when no lamp has them: their number is compiled into every lit material, so a lamp that comes on
 * costs no compile in the middle of play.
 *
 * - **Under a roof** a lamp is drawn only with a shadow, so none ever shines through a wall. The
 *   farther ones keep their glowing glass and light nothing.
 *   Its light hangs toward the middle of the room and over the lamp (`hung`), as the light of a room
 *   does that its walls throw back. A lantern stands on the floor: from there, light would leave the
 *   windows only upward.
 * - **In the open** a lamp needs no shadow and gets none, and burns where it is.
 * - A shadow is six views of the blocks and the placed objects and creatures (LAMP_LAYER), never of
 *   trees and grass. It is drawn again only when one of those changes, or a creature in reach moves.
 */

/** Lights that cast a shadow, for lamps under a roof, and lights that do not. */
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
/** A lamp keeps its light until another is nearer by this share. */
const KEEPS = 0.8;
/** Shares of full strength a second, coming on and going out. */
const FADE = 4;
/** Nothing this near a lamp shades it: its own frame and brim. */
const OWN_BODY = 0.35;
/** Milliseconds between shadows of a creature that walks, and of one that only breathes. */
const WALKING_MILLIS = 1000 / 30;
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
  drawnAt: number;
  /** The creatures its shadow was last drawn with: x, y, z and yaw each. */
  readonly poses: number[];
}

interface Place {
  /** The Ground this was asked of. */
  readonly ground: Ground;
  readonly at: Vector3;
  readonly roofed: boolean;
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

/** Where the light of a lamp at `at` hangs: up as far as there is room, then half way between the walls. */
export function hung(ground: Ground, at: Vector3, reach: number): Vector3 {
  const { origin, blockMeters: bm } = ground.store.volume;
  const most = Math.floor((reach * HANGS) / bm);
  const cell = { x: Math.floor((at.x - origin.x) / bm), y: Math.floor((at.y - origin.y) / bm), z: Math.floor((at.z - origin.z) / bm) };
  const free = (dx: number, dy: number, dz: number, limit: number): number => {
    let n = 0;
    while (n < limit && !ground.solidAt({ x: cell.x + dx * (n + 1), y: cell.y + dy * (n + 1), z: cell.z + dz * (n + 1) })) n++;
    return n;
  };
  const up = free(0, 1, 0, most);
  cell.y += up;
  const between = (dx: number, dz: number) => MathUtils.clamp((free(dx, 0, dz, 2 * most) - free(-dx, 0, -dz, 2 * most)) / 2, -most, most);
  return new Vector3(at.x + between(1, 0) * bm, at.y + up * bm, at.z + between(0, 1) * bm);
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
        light.decay = ROOM_DECAY;
        light.shadow.bias = -0.003;
        light.shadow.normalBias = 0.06;
        light.shadow.radius = 1.5;
        light.shadow.autoUpdate = false;
        // Drawn once from the start: a program with shadow maps needs them, whatever they hold.
        light.shadow.needsUpdate = true;
      }
      this.group.add(light);
      this.#slots.push({ light, shaded, lamp: undefined, wanted: false, level: 0, drawnAt: -Infinity, poses: [] });
    }
  }

  /** A block or a placed object changed: the shadows are drawn again. */
  invalidate(): void {
    for (const s of this.#slots) if (s.shaded) s.light.shadow.needsUpdate = true;
  }

  /** Call once a frame, before rendering. Returns whether a lamp's shadow has to be drawn. */
  update({ lamps, focus, ground, creatures }: LampView, nowMillis: number, seconds: number): boolean {
    const near = this.#nearest(lamps, focus, ground);
    for (const s of this.#slots) s.wanted = s.lamp !== undefined && near.includes(s.lamp);
    for (const lamp of near) {
      if (this.#slots.some((s) => s.lamp === lamp)) continue;
      const shaded = this.#places.get(lamp)!.roofed;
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
      if (!s.light.shadow.needsUpdate) continue;
      s.drawnAt = nowMillis;
      draw = true;
    }
    return draw;
  }

  dispose(): void {
    for (const s of this.#slots) s.light.dispose();
  }

  /** The burning lamps to draw: the nearest under a roof and the nearest in the open, each up to its share of the lights. */
  #nearest(lamps: readonly Lamp[], focus: readonly [number, number, number], ground: Ground | undefined): Lamp[] {
    if (!ground) return [];
    const places = new Map<Lamp, Place>();
    const ranked: { lamp: Lamp; far: number; roofed: boolean }[] = [];
    for (const lamp of lamps) {
      if (lamp.strength <= 0.001) continue;
      lamp.anchor.getWorldPosition(this.#at);
      let place = this.#places.get(lamp);
      if (!place || place.ground !== ground || !place.at.equals(this.#at)) {
        const at = this.#at.clone(), indoors = roofed(ground, at);
        place = { ground, at, roofed: indoors, light: indoors ? hung(ground, at, lamp.distance) : at };
      }
      places.set(lamp, place);
      const held = this.#slots.some((s) => s.lamp === lamp && s.wanted);
      ranked.push({ lamp, roofed: place.roofed, far: Math.hypot(place.at.x - focus[0], place.at.y - focus[1], place.at.z - focus[2]) * (held ? KEEPS : 1) });
    }
    this.#places = places;
    ranked.sort((a, b) => a.far - b.far);
    return [
      ...ranked.filter((r) => r.roofed).slice(0, SHADED_LAMPS),
      ...ranked.filter((r) => !r.roofed).slice(0, OPEN_LAMPS),
    ].map((r) => r.lamp);
  }

  /** Puts a slot's light where its lamp is, as bright as it burns. */
  #light(s: Slot, seconds: number): void {
    // A roof built over a lamp, or taken away, changes the kind of light it needs.
    const place = s.lamp && this.#places.get(s.lamp);
    const fits = place !== undefined && place.roofed === s.shaded;
    s.level = place && !fits ? 0 : MathUtils.clamp(s.level + (s.wanted ? FADE : -FADE) * seconds, 0, 1);
    if (s.lamp && !(s.wanted && fits) && s.level === 0) s.lamp = undefined;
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
    s.light.color.copy(s.lamp.color);
    s.light.intensity = s.lamp.intensity * s.lamp.strength * s.level;
  }

  /** Whether the creatures in a lamp's reach have to be drawn into its shadow again. */
  #stirred(s: Slot, creatures: readonly Object3D[], nowMillis: number): boolean {
    const reach = s.light.distance + 1;
    const now: number[] = [];
    for (const { position: p, rotation: r } of creatures) if (p.distanceTo(s.light.position) < reach) now.push(p.x, p.y, p.z, r.y);
    const was = s.poses;
    const walked = now.length !== was.length || now.some((v, i) => Math.abs(v - was[i]!) > 0.004);
    if (!walked && now.length === 0) return false;
    if (nowMillis - s.drawnAt < (walked ? WALKING_MILLIS : BREATHING_MILLIS)) return false;
    was.length = 0;
    was.push(...now);
    return true;
  }
}
