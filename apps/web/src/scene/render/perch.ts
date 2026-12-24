import type { BlockVolumeSpec, Construction, Entity, ObjectRule, Vec3 } from "@symbios/contracts";
import { type VisualPose, wrapAngle } from "../stream/interpolation.ts";
import { liesDown, onStep } from "./creature.ts";
import { SEAT_TOP, SITS_OUT } from "./desk.ts";

/**
 * Where a creature's model is drawn when that is not its own position: in a bed, on a seat or a rug, at a
 * machine, against a ladder's rungs or right before an animal that it strokes. The kernel's walk ends beside a bed, a seat or a desk and climbs up the middle
 * of a ladder's cell, and the entity stays there. Pure and cosmetic.
 */

export interface Stance extends Vec3 {
  yaw: number;
}

export interface Perch extends Stance {
  readonly kind: "bed" | "seat" | "rug" | "desk" | "ladder" | "beside";
  /** The same while the creature stays on the same bed, on the same seat, at the same desk or in the same column of rungs. */
  readonly id: string;
  /** On a ladder: how far up its block the creature is, from 0 to 1. The rungs repeat with each block. */
  readonly rung?: number;
}

export interface Surroundings {
  readonly volume: BlockVolumeSpec;
  readonly entities: ReadonlyMap<string, Entity>;
  readonly objects: readonly ObjectRule[];
  /** An asset's height in metres. */
  height(assetId: string): number | undefined;
  /** Where one sits on an asset that says so, in its own frame: a chair, whose back is higher than its seat. */
  seat?(assetId: string): Vec3 | undefined;
  /** World Y of the block that would hold a creature's feet up there, if any. */
  support?(x: number, y: number, z: number): number | undefined;
}

const VOXEL = 1 / 16;
/** The desk with the machine. To the world it is one more thing to rest at. */
const MACHINE = "furniture.terminal";
/** furniture.bed: the turned-down blanket's top, under a sleeper's back and a sitter's seat. */
const BED_TOP = 7 * VOXEL;
/** How far toward its foot the bed holds the sleeper: the crown clears the wall behind the headboard. */
const BED_FOOTWARD = 2 * VOXEL;
/** How far from the bed's middle one sits on its long edge. */
const BED_EDGE = 4.5 * VOXEL;
/** From the middle of a ladder's cell out to the climber's: the paws and boots reach the rungs. */
const LADDER_OUT = 5.5 * VOXEL;
/** A seat no lower and no higher than this, or the creature sits on the ground. */
const SEAT_METERS = { min: 0.2, max: 0.75 };
/** Something no higher than this is a rug: one walks over it, and sits on it as on the ground. */
export const RUG_METERS = 0.1;
/** A bed this near the creature's middle, on its floor, is the one it sleeps in. */
const BED_REACH = 0.8;
/**
 * From the middle of a creature to that of an animal whose head is under its right paw, ahead and aside, in
 * metres: the muzzle goes past its flank, under the arm. And the farthest that it is moved for that.
 */
const STROKES = { ahead: 0.95, aside: 0.42 }, STEPS_UP = 0.8;
/** Feet this far over the floor are on the rungs. */
const OFF_FLOOR = 0.04;

/** The footprint centre and yaw of a grid-placed object: its integer anchor is authoritative (ADR 0012). */
export function objectStance(c: Construction, volume: BlockVolumeSpec): Stance {
  const { width, depth } = across(c);
  const { origin, blockMeters } = volume;
  return {
    x: origin.x + (c.anchor.x + width / 2) * blockMeters,
    y: origin.y + c.anchor.y * blockMeters,
    z: origin.z + (c.anchor.z + depth / 2) * blockMeters,
    yaw: (c.rotation * Math.PI) / 2,
  };
}

/** The footprint along the world's x and z: an odd quarter turn swaps its sides. */
export function across(c: Construction): { width: number; depth: number } {
  const { width, depth } = c.footprint;
  return c.rotation % 2 === 1 ? { width: depth, depth: width } : { width, depth };
}

/** `right` and `front` metres from `s`, in its own frame (front is +Z at yaw 0). */
function from(s: Stance, right: number, front: number): { x: number; z: number } {
  const sin = Math.sin(s.yaw), cos = Math.cos(s.yaw);
  return { x: s.x + right * cos + front * sin, z: s.z - right * sin + front * cos };
}

const isBed = (e: Entity | undefined): e is Entity & { construction: Construction } =>
  e?.construction !== undefined && e.affordances?.includes("sleep") === true;

/** Where the creature at `pose` is drawn, or undefined when that is its own position. */
export function perchFor(pose: Vec3 & Pick<VisualPose, "yaw" | "visualSpeed" | "activity">, asleep: boolean | undefined, around: Surroundings): Perch | undefined {
  const { activity } = pose;
  if (liesDown(asleep, activity)) return bedPerch(pose, around);
  if (activity?.kind === "rest" && activity.phase === "perform") return seatPerch(pose, around);
  if (activity?.kind === "handle_animal" && activity.how === "stroke" && activity.phase === "perform") return strokePerch(pose, around);
  return ladderPerch(pose, around);
}

/** So near to an animal that its paw is on it, on the way between them. */
function strokePerch(pose: Vec3 & Pick<VisualPose, "yaw" | "activity">, { entities }: Surroundings): Perch | undefined {
  const animal = entities.get(pose.activity?.targetEntityId ?? "");
  if (!animal) return undefined;
  const { x, z } = animal.transform.position, dx = x - pose.x, dz = z - pose.z, far = Math.hypot(dx, dz);
  if (far < 0.05) return undefined;
  const yaw = Math.atan2(dx, dz), ideal = from({ x, y: pose.y, z, yaw }, STROKES.aside, -STROKES.ahead);
  const sx = ideal.x - pose.x, sz = ideal.z - pose.z, step = Math.min(1, STEPS_UP / Math.hypot(sx, sz));
  return { kind: "beside", id: `beside ${animal.id}`, x: pose.x + sx * step, y: pose.y, z: pose.z + sz * step, yaw };
}

/** The bed the sleep names; a sleeper whose target is not known has the bed it stands next to. */
function bedPerch(pose: Vec3 & Pick<VisualPose, "activity">, { entities, volume }: Surroundings): Perch | undefined {
  const target = pose.activity?.kind === "sleep" && pose.activity.targetEntityId ? entities.get(pose.activity.targetEntityId) : undefined;
  let bed = isBed(target) ? target : undefined;
  if (target === undefined) {
    let nearest = BED_REACH;
    for (const e of entities.values()) {
      if (!isBed(e)) continue;
      const at = objectStance(e.construction, volume);
      if (Math.abs(at.y - pose.y) > volume.blockMeters) continue;
      const { width, depth } = across(e.construction);
      const half = volume.blockMeters / 2;
      const away = Math.hypot(Math.max(0, Math.abs(pose.x - at.x) - width * half), Math.max(0, Math.abs(pose.z - at.z) - depth * half));
      if (away >= nearest) continue;
      nearest = away;
      bed = e;
    }
  }
  if (bed === undefined) return undefined;
  const at = objectStance(bed.construction, volume);
  // A bed's head is its −Z side, where the sleep clip's crown points.
  return { kind: "bed", id: `bed ${bed.id}`, ...from(at, 0, BED_FOOTWARD), y: at.y + BED_TOP, yaw: at.yaw };
}

function seatPerch(pose: Vec3 & Pick<VisualPose, "yaw" | "activity">, { entities, volume, height, seat: sits }: Surroundings): Perch | undefined {
  const seat = entities.get(pose.activity?.targetEntityId ?? "");
  if (seat?.construction === undefined || !seat.affordances?.includes("rest")) return undefined;
  const at = objectStance(seat.construction, volume);
  // On the stool before the screen, and turned to it.
  if (seat.placedItemType === MACHINE) return { kind: "desk", id: `desk ${seat.id}`, ...from(at, 0, SITS_OUT), y: at.y + SEAT_TOP, yaw: wrapAngle(at.yaw + Math.PI) };
  const id = `seat ${seat.id}`;
  if (isBed(seat)) {
    // On the long edge the creature came to, its back to the other one.
    const right = (pose.x - at.x) * Math.cos(at.yaw) - (pose.z - at.z) * Math.sin(at.yaw);
    const side = right < 0 ? -1 : 1;
    return { kind: "seat", id, ...from(at, side * BED_EDGE, 0), y: at.y + BED_TOP, yaw: wrapAngle(at.yaw + (side * Math.PI) / 2) };
  }
  // With its back to the chair's.
  const own = sits?.(seat.assetId);
  if (own) return { kind: "seat", id, ...from(at, own.x, own.z), y: at.y + own.y, yaw: at.yaw };
  const top = height(seat.assetId);
  if (top === undefined || top > SEAT_METERS.max) return undefined;
  const dx = pose.x - at.x, dz = pose.z - at.z;
  const toward = Math.hypot(dx, dz) < 1e-3 ? pose.yaw : Math.atan2(dx, dz);
  // In the middle of a rug, and turned to where it came from.
  if (top <= RUG_METERS) return { kind: "rug", id: `rug ${seat.id}`, x: at.x, y: at.y + top, z: at.z, yaw: toward };
  if (top < SEAT_METERS.min) return undefined;
  // Square on the seat, facing the side it came from.
  const quarter = Math.PI / 2;
  return { kind: "seat", id, x: at.x, y: at.y + top, z: at.z, yaw: wrapAngle(at.yaw + Math.round((toward - at.yaw) / quarter) * quarter) };
}

/** The ladder whose cell holds these feet, if any. */
export function ladderAt(feet: Vec3, { entities, objects, volume }: Pick<Surroundings, "entities" | "objects" | "volume">): Entity | undefined {
  const { origin, blockMeters } = volume;
  const x = Math.floor((feet.x - origin.x) / blockMeters);
  // A climb ends on a block's edge, give or take the float.
  const y = Math.floor((feet.y - origin.y) / blockMeters + 1e-6);
  const z = Math.floor((feet.z - origin.z) / blockMeters);
  for (const e of entities.values()) {
    const c = e.construction;
    if (c === undefined || c.state !== "complete" || c.anchor.x !== x || c.anchor.y !== y || c.anchor.z !== z) continue;
    if (objects.some((o) => o.climbable === true && o.itemType === e.placedItemType)) return e;
  }
  return undefined;
}

/** On the rungs of the ladder it is in: off the floor, and not walking through the cell. */
function ladderPerch(pose: Vec3 & Pick<VisualPose, "visualSpeed">, around: Surroundings): Perch | undefined {
  const ladder = ladderAt(pose, around);
  if (ladder === undefined) return undefined;
  const floor = around.support?.(pose.x, pose.y, pose.z);
  if (floor !== undefined && Math.abs(pose.y - floor) <= OFF_FLOOR) return undefined;
  const { volume } = around;
  const c = ladder.construction!;
  const at = objectStance(c, volume);
  const height = (pose.y - volume.origin.y) / volume.blockMeters;
  const rung = height - Math.floor(height);
  // Its speed falls only over some frames. A walk crosses the cell on a whole step, and a climb runs up its middle.
  const climbing = !onStep(rung) && Math.hypot(pose.x - at.x, pose.z - at.z) < 0.03;
  if (pose.visualSpeed > 0.12 && !climbing) return undefined;
  // The rungs hang on the object's −Z side.
  return { kind: "ladder", id: `ladder ${c.anchor.x} ${c.anchor.z} ${c.rotation}`, ...from(at, 0, LADDER_OUT), y: pose.y, yaw: wrapAngle(at.yaw + Math.PI), rung };
}
