import type { Vec3 } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";

export interface WaterContact extends Vec3 {
  /** False for the sea, true for every other body. */
  inland: boolean;
  /** The body the surface belongs to. */
  body: string;
}

/** The block layer whose cell holds a water level: the cell with bottom < level <= top. */
export function levelLayer(ground: Ground, levelMm: number): number {
  const v = ground.store.volume;
  return Math.ceil((levelMm - Math.round(v.origin.y * 1000)) / Math.round(v.blockMeters * 1000)) - 1;
}

/**
 * Find the nearest reachable exposed water surface within a crouching Sprout's reach, at the
 * authoritative elevation of its feet. A surface is the top of a verified water body at
 * `levelMm / 1000`; a cell a solid block directly covers at its top is not exposed. A water entity
 * may be anchored to dry land, so the target only turns the creature toward the water.
 */
export function shoreContact(ground: Ground, pose: Vec3 & { yaw: number }, target?: Vec3, body?: string): WaterContact | undefined {
  const dx = target ? target.x - pose.x : 0;
  const dz = target ? target.z - pose.z : 0;
  const angle = Math.hypot(dx, dz) > 0.05 ? Math.atan2(dx, dz) : pose.yaw;
  const forwardX = Math.sin(angle);
  const forwardZ = Math.cos(angle);
  // A muzzle-length out from the boots; leave room inside the cell for the cheeks beside the muzzle.
  const desiredX = pose.x + forwardX * 0.94;
  const desiredZ = pose.z + forwardZ * 0.94;
  const maxReach = 1.18;
  const v = ground.store.volume;
  const bm = v.blockMeters;
  const inset = Math.min(bm / 4, 4 / 16);
  const cx = Math.floor((pose.x - v.origin.x) / bm);
  const cz = Math.floor((pose.z - v.origin.z) / bm);
  const radius = Math.ceil(maxReach / bm);
  // Levels this high above or below the boots can be reached: -0.08 <= pose.y - level <= 0.30.
  const lowLayer = Math.max(0, levelLayer(ground, Math.floor((pose.y - 0.3) * 1000)));
  const highLayer = Math.min(v.size.y - 1, levelLayer(ground, Math.ceil((pose.y + 0.08) * 1000)));
  let best: WaterContact | undefined;
  let bestDistance = Infinity;
  for (let by = lowLayer; by <= highLayer; by++) {
    for (let z = cz - radius; z <= cz + radius; z++) {
      for (let x = cx - radius; x <= cx + radius; x++) {
        const water = ground.waterAtCell({ x, y: by, z });
        if (!water || (body !== undefined && water.id !== body) || levelLayer(ground, water.levelMm) !== by) continue;
        const y = water.levelMm / 1000;
        if (pose.y - y > 0.3 || pose.y - y < -0.08) continue;
        if (covered(ground, x, by, z, water.levelMm)) continue;
        const left = v.origin.x + x * bm;
        const back = v.origin.z + z * bm;
        const wx = Math.max(left + inset, Math.min(left + bm - inset, desiredX));
        const wz = Math.max(back + inset, Math.min(back + bm - inset, desiredZ));
        const vx = wx - pose.x;
        const vz = wz - pose.z;
        if (Math.hypot(vx, vz) > maxReach || vx * forwardX + vz * forwardZ <= 0) continue;
        const distance = (wx - desiredX) ** 2 + (wz - desiredZ) ** 2;
        if (distance < bestDistance) {
          best = { x: wx, y, z: wz, inland: water.kind !== "sea", body: water.id };
          bestDistance = distance;
        }
      }
    }
  }
  return best;
}

/** World y, in millimetres, of the top of block layer `by`. */
export function layerTopMm(ground: Ground, by: number): number {
  const v = ground.store.volume;
  return Math.round(v.origin.y * 1000) + (by + 1) * Math.round(v.blockMeters * 1000);
}

/** True when a solid block lies directly over a cell whose level reaches the cell's top. */
export function covered(ground: Ground, x: number, by: number, z: number, levelMm: number): boolean {
  return levelMm >= layerTopMm(ground, by) && ground.solidAt({ x, y: by + 1, z });
}
