import type { BlockPos, ObservedBlocks, Vec3 } from "@symbios/contracts";

/** The centre of cell b in metres: blocks.origin + blocks.blockMeters × (b + 0.5). */
export function cellCentre(blocks: ObservedBlocks, b: BlockPos): Vec3 {
  const m = blocks.blockMeters;
  return {
    x: blocks.origin.x + m * (b.x + 0.5),
    y: blocks.origin.y + m * (b.y + 0.5),
    z: blocks.origin.z + m * (b.z + 0.5),
  };
}

export function sameCell(a: BlockPos, b: BlockPos): boolean {
  return a.x === b.x && a.y === b.y && a.z === b.z;
}
