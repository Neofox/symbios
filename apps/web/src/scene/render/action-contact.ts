import type { Vec3 } from "@symbios/contracts";
import { cellHeight, pondLevelAt, type TerrainData, worldToCell } from "../terrain/terrain-data.ts";

export interface WaterContact extends Vec3 {
  inland: boolean;
}

/** Find water within a crouching Sprout's reach. A water entity may be anchored to dry land. */
export function shoreContact(t: TerrainData, pose: Vec3 & { yaw: number }, target?: Vec3): WaterContact | undefined {
  const dx = target ? target.x - pose.x : 0;
  const dz = target ? target.z - pose.z : 0;
  const angle = Math.hypot(dx, dz) > 0.05 ? Math.atan2(dx, dz) : pose.yaw;
  const forwardX = Math.sin(angle);
  const forwardZ = Math.cos(angle);
  // A muzzle-length out from the boots; leave room inside the cell for the cheeks beside the muzzle.
  const desiredX = pose.x + forwardX * 0.94;
  const desiredZ = pose.z + forwardZ * 0.94;
  const maxReach = 1.18;
  const cs = t.cellSizeMeters;
  const inset = Math.min(cs / 4, 4 / 16);
  const [cx, cz] = worldToCell(t, pose.x, pose.z);
  const radius = Math.ceil(maxReach / cs);
  let best: WaterContact | undefined;
  let bestDistance = Infinity;
  for (let z = cz - radius; z <= cz + radius; z++) {
    for (let x = cx - radius; x <= cx + radius; x++) {
      const pond = pondLevelAt(t, x, z);
      const y = pond ?? t.seaLevelMeters;
      if (pond === undefined && t.origin.y + cellHeight(t, x, z) * t.heightStepMeters >= y) continue;
      if (pose.y - y > 0.30 || pose.y - y < -0.08) continue;
      const left = t.origin.x + x * cs;
      const back = t.origin.z + z * cs;
      const wx = Math.max(left + inset, Math.min(left + cs - inset, desiredX));
      const wz = Math.max(back + inset, Math.min(back + cs - inset, desiredZ));
      const vx = wx - pose.x;
      const vz = wz - pose.z;
      if (Math.hypot(vx, vz) > maxReach || vx * forwardX + vz * forwardZ <= 0) continue;
      const distance = (wx - desiredX) ** 2 + (wz - desiredZ) ** 2;
      if (distance < bestDistance) {
        best = { x: wx, y, z: wz, inland: pond !== undefined };
        bestDistance = distance;
      }
    }
  }
  return best;
}
