import { type Material, Vector4 } from "three";
import type { Ground } from "../blocks/ground.ts";

/**
 * The level-slice cutaway (plan 6): while the followed creature, or the orbit target once the camera is
 * close, is enclosed by blocks, the terrain above its head is not drawn near it, so a building's inside
 * shows from above. It replaces the cabin's per-asset roof cutaway with one rule for any building,
 * including one the creature builds itself, since nothing marks roof cells in the chunk meshes.
 *
 * Enclosed means covered overhead in the target's column and in the four columns two blocks away along
 * ±x and ±z. Under a one-block eave, or on a ladder against an outer wall, the outward column is open, so
 * the roof stays drawn while the creature repairs it from outside.
 *
 * While the followed creature lies down the cut drops to the window sills, so the walls do not hide it from
 * a low camera. The enclosure is probed at the standing headroom either way: the pose moves the cut, never
 * the decision to slice.
 *
 * The cut is cosmetic and drawn only: the view materials of the terrain (terrain-lod.ts) and of the
 * entities that reach above the cut (entities.ts, never a creature) discard it, the shadow pass keeps it
 * all, and a pick passes through what is not drawn (`drawnHit`).
 */
export interface LevelSlice {
  /** Centre of the cut, world metres: the target's feet. */
  readonly x: number;
  /** World y above which terrain is cut: over the feet, four blocks of headroom standing and two lying. */
  readonly y: number;
  readonly z: number;
  /** Horizontal radius of the cut, in metres. */
  readonly radius: number;
}

/** A point in world metres; a three.js Vector3 is one. */
export interface Point {
  readonly x: number;
  readonly y: number;
  readonly z: number;
}

/** The cut's reach around the target: a cottage's whole roof from anywhere inside it. */
export const SLICE_RADIUS_METERS = 6;
/** A creature stands with four blocks of headroom (internal/world/blocknav.go). */
const HEADROOM_BLOCKS = 4;
/**
 * The cut over a lying creature: the highest that shows the whole sleeper and its bed from the follow
 * camera. The cottage's sills are at this height, and its bed, table and lantern end below it.
 */
const LYING_CUT_BLOCKS = 2;
/** How far out the enclosure is probed, in blocks: past a one-block eave. */
const PROBE_BLOCKS = 2;
const PROBES = [[0, 0], [1, 0], [-1, 0], [0, 1], [0, -1]] as const;
/** Faces lying on the cut stay drawn; the terrain shader uses the same margin. */
export const ON_CUT_METERS = 0.001;

/** The slice at `feet` whether or not the target is enclosed: what the manual toggle forces. Lower when `lying`. */
export function sliceAt(ground: Ground, feet: Point, lying = false): LevelSlice {
  return { x: feet.x, y: feet.y + (lying ? LYING_CUT_BLOCKS : HEADROOM_BLOCKS) * ground.store.volume.blockMeters, z: feet.z, radius: SLICE_RADIUS_METERS };
}

/**
 * The slice for a target at `feet`, or undefined when it is not enclosed: the highest solid top
 * (`ground.exterior`) is above its standing head (feet + 4 blocks, also when `lying`) in its own column and
 * in the four columns two blocks away along ±x and ±z.
 */
export function levelSlice(ground: Ground, feet: Point, lying = false): LevelSlice | undefined {
  const head = feet.y + HEADROOM_BLOCKS * ground.store.volume.blockMeters;
  const reach = PROBE_BLOCKS * ground.store.volume.blockMeters;
  for (const [dx, dz] of PROBES) {
    const top = ground.exterior(feet.x + dx * reach, feet.z + dz * reach)?.topY;
    if (top === undefined || top <= head) return undefined;
  }
  return sliceAt(ground, feet, lying);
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

/** Whether the slice cuts `point`: above its level and within its radius. The terrain shader keeps this rule. */
export function inSlice(s: LevelSlice, point: Point): boolean {
  return point.y > s.y + ON_CUT_METERS && Math.hypot(point.x - s.x, point.z - s.z) < s.radius;
}

/** The nearest of `hits` (nearest first) that the slice leaves drawn: a pick passes through the cut. */
export function drawnHit<H extends { readonly point: Point }>(hits: readonly H[], s: LevelSlice | undefined): H | undefined {
  return s === undefined ? hits[0] : hits.find((h) => !inSlice(s, h.point));
}

/** The slice as a shader reads it: x, y, z and radius, with radius 0 for none. Shared by every program it cuts. */
export interface SliceUniform {
  readonly value: Vector4;
}

export function sliceUniform(): SliceUniform {
  return { value: new Vector4(0, 0, 0, 0) };
}

/** Writes `s` (or no slice) into the uniform: compiles nothing. */
export function writeSlice(u: SliceUniform, s: LevelSlice | undefined): void {
  if (s === undefined) u.value.set(0, 0, 0, 0);
  else u.value.set(s.x, s.y, s.z, s.radius);
}

/**
 * A copy of `base` that the slice in `u` cuts: `base`'s own shader, then a discard of every fragment
 * `inSlice` cuts. Only the view pass runs it: the shadow pass draws three's depth material, so what is cut
 * still casts its shadow.
 */
export function slicedMaterial<M extends Material>(base: M, u: SliceUniform): M {
  const m = base.clone() as M;
  m.name = `${base.name}_sliced`;
  m.customProgramCacheKey = () => `${base.customProgramCacheKey()}_slice`;
  m.onBeforeCompile = (shader, renderer) => {
    base.onBeforeCompile(shader, renderer);
    shader.uniforms.uSlice = u;
    shader.vertexShader = shader.vertexShader
      .replace("#include <common>", "#include <common>\nvarying vec3 vSliceWorld;")
      .replace("#include <project_vertex>", "#include <project_vertex>\nvSliceWorld = (modelMatrix * vec4(transformed, 1.0)).xyz;");
    shader.fragmentShader = shader.fragmentShader
      .replace("#include <common>", "#include <common>\nuniform vec4 uSlice;\nvarying vec3 vSliceWorld;")
      .replace(
        "#include <clipping_planes_fragment>",
        `#include <clipping_planes_fragment>
if (uSlice.w > 0.0 && vSliceWorld.y > uSlice.y + ${ON_CUT_METERS.toFixed(3)} && distance(vSliceWorld.xz, uSlice.xz) < uSlice.w) discard;`,
      );
  };
  return m;
}

/**
 * The `c` toggle's state: `auto` slices while the target is enclosed; `forced` slices wherever the target
 * is; `cleared` never slices. A string union, not an enum (erasable TypeScript).
 */
export type SliceMode = "auto" | "forced" | "cleared";

/** Chooses the slice drawn each frame, and turns the manual toggle into a mode. */
export class LevelSliceControl {
  mode: SliceMode = "auto";
  #drawn: LevelSlice | undefined;

  /** The slice of the last update, if any. */
  get drawn(): LevelSlice | undefined {
    return this.#drawn;
  }

  /**
   * The slice to draw: in `auto`, the level slice at `focus` (the followed creature's feet, or the close
   * orbit target's), when enclosed; when `forced`, a slice at `focus`, or at `centre` (the orbit target's
   * feet) without one; when `cleared`, or without a verified ground, none. `lying` is the followed
   * creature's pose and lowers the cut.
   */
  update(ground: Ground | undefined, focus: Point | undefined, centre: Point | undefined, lying = false): LevelSlice | undefined {
    const at = this.mode === "forced" ? (focus ?? centre) : focus;
    this.#drawn =
      ground === undefined || at === undefined || this.mode === "cleared" ? undefined : this.mode === "forced" ? sliceAt(ground, at, lying) : levelSlice(ground, at, lying);
    return this.#drawn;
  }

  /** The manual toggle: clears a drawn slice, enclosed or not, and forces one where none is drawn. */
  toggle(): void {
    this.mode = this.#drawn === undefined ? "forced" : "cleared";
  }
}
