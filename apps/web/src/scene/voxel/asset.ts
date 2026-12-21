import type { AssetCategory, GridFootprint } from "@symbios/contracts";
import type { Paint, VoxelGrid } from "./grid.ts";
import type { Palette } from "./palette.ts";

/**
 * Editable asset source format ("procedural" in AssetManifest.source.format).
 *
 * A source is a TypeScript module under assets/source/ whose default export is
 * an AssetSource. It builds voxel grids with the DSL in grid.ts, arranges them
 * as a part hierarchy (rigid segments with joints, Stonehearth-style), and may
 * declare keyframed clips. The pipeline (src/scene/pipeline/build-assets.ts)
 * meshes each part, bakes clips into glTF animations and writes the runtime
 * GLB plus the AssetManifest entry. Sources import only types
 * (`export default { ... } satisfies AssetSource`), so they stay plain
 * data-producing functions.
 *
 * Units: voxels (1/16 m, ADR 0003). The asset pivot is the bottom centre of
 * the footprint, the asset faces +Z, and +Y is up.
 */

export interface PartDef {
  /** Unique node name within the asset (lower_snake_case). */
  name: string;
  grid?: VoxelGrid;
  /** Voxel coordinate in `grid` that sits on this part's joint (local origin). Default [0,0,0]. */
  origin?: [number, number, number];
  /** Joint position relative to the parent's joint, in voxels. Roots are relative to the asset pivot. */
  at?: [number, number, number];
  /** Wind weight ramp (voxel heights in grid space). */
  sway?: { fromY: number; ramp: number };
  /**
   * Renderer hints stored in glTF node extras under "symbios":
   * - cutaway: "roof" | "upper" (hidden when the camera looks inside)
   * - variant: { growthStage?: GrowthStage; fill?: "full" | "partial" | "empty" }
   * - light: { color: hex, intensity, distance } (point light at the joint, night only)
   * - float: true (the part rides on its entity's water body surface, e.g. lily pads)
   */
  hints?: { float?: true; [hint: string]: unknown };
  children?: PartDef[];
}

export interface ClipKey {
  /** Normalised time 0..1 within the clip. */
  t: number;
  /** Rotation as Euler XYZ degrees, or translation offset in voxels. */
  v: [number, number, number];
}

export interface ClipTrack {
  part: string;
  path: "rotation" | "translation";
  keys: ClipKey[];
}

export interface ClipDef {
  name: string;
  loop: boolean;
  durationMillis: number;
  tracks: ClipTrack[];
}

export interface AttachmentDef {
  name: string;
  /** Voxels, asset pivot space. */
  at: [number, number, number];
  yaw: number;
}

export interface BuildContext {
  palette: Palette;
  /** Palette index by name (throws on unknown names). */
  c(name: string): number;
  grid(sx: number, sy: number, sz: number): VoxelGrid;
  rng(seed: number): () => number;
  hash3(x: number, y: number, z: number, seed?: number): number;
  noise2(x: number, z: number, seed?: number): number;
  /** Picks a colour from a ramp with stable per-voxel variation (no white noise: clustered by `scale`). */
  ramp(names: string[], seed: number, scale?: number): Paint;
}

export interface BuildResult {
  parts: PartDef[];
  clips?: ClipDef[];
  attachments?: AttachmentDef[];
}

export interface AssetSource {
  assetId: string;
  version: number;
  category: AssetCategory;
  footprint: GridFootprint;
  blocksNavigation: boolean;
  provenance: { author: string; tool: string; notes?: string };
  /**
   * Downsampling factors for distant levels of detail, baked into the GLB as
   * extra `<part>__lod<f>` nodes. Default: [2, 4] for flora and props (they are
   * instanced across the island), none otherwise. `[]` disables.
   */
  lods?: number[];
  build(ctx: BuildContext): BuildResult;
}
