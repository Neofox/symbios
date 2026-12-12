import type { BlockPos, BlockVolumeSpec, LabFrame, LabStart, LabSurface } from "@symbios/contracts";
import {
  Color, Group, InstancedMesh, Matrix4, Mesh, MeshBasicMaterial, MultiplyBlending, PlaneGeometry, RingGeometry,
} from "three";
import type { CameraView } from "./camera.ts";

export function surfaceCenter(v: BlockVolumeSpec, bed: BlockPos): [number, number, number] {
  const b = v.blockMeters;
  return [v.origin.x + (bed.x + 0.5) * b, v.origin.y + (bed.y + 1) * b, v.origin.z + (bed.z + 0.5) * b];
}

/** Frame the selected patch, including nearby context on small experiments. */
export function sampleView(start: LabStart, tiles: readonly LabSurface[] = [], bed = start.defaultSupport): CameraView {
  const v = start.blocks.volume;
  // A steep rim may hide the bed from a three-quarter view. Keep the upper edge
  // within half a block of its footing when projected onto the inspected bed.
  let rise = 0;
  for (const { support } of tiles) {
    if (Math.abs(support.x - bed.x) <= 1 && Math.abs(support.z - bed.z) <= 1) rise = Math.max(rise, support.y - bed.y);
  }
  return { target: surfaceCenter(v, bed), height: v.blockMeters * Math.min(16, v.size.x, v.size.z) * 0.76,
    pitch: Math.min(1.51, Math.max(0.85, Math.atan2(rise, 0.45))), yaw: 0.46, perspective: false };
}

/** One instanced draw for up to 256 sampled ground faces. Retains the ground's voxel colours and shading. */
export class FieldOverlay {
  readonly group = new Group();
  readonly tiles: InstancedMesh<PlaneGeometry, MeshBasicMaterial>;
  readonly marker: Mesh<RingGeometry, MeshBasicMaterial>;
  readonly #volume: BlockVolumeSpec;
  readonly #matrix = new Matrix4();
  readonly #tone = new Color();

  constructor(volume: BlockVolumeSpec) {
    this.#volume = volume;
    const b = volume.blockMeters;
    const geometry = new PlaneGeometry(b, b).rotateX(-Math.PI / 2);
    this.tiles = new InstancedMesh(geometry, new MeshBasicMaterial({
      blending: MultiplyBlending, premultipliedAlpha: true, transparent: true, depthWrite: false, toneMapped: false, polygonOffset: true, polygonOffsetFactor: -1,
    }), 256);
    this.tiles.frustumCulled = false;
    // Four sides in the block grid, thick enough to read beside leaves or moving water.
    const ring = new RingGeometry(b * 0.61, b * 0.69, 4, 1, Math.PI / 4).rotateX(-Math.PI / 2);
    this.marker = new Mesh(ring, new MeshBasicMaterial({ color: 0xffed88, toneMapped: false, transparent: true, depthWrite: false }));
    this.marker.renderOrder = 2;
    this.group.add(this.tiles, this.marker);
    this.clear();
  }

  apply(frame: LabFrame): void {
    let count = 0;
    const mlPerMm = 1000 * this.#volume.blockMeters ** 2;
    for (const tile of frame.tiles) {
      const moisture = (tile.soil?.moisturePermille ?? 0) / 1000;
      // Film volume includes the pending share. A shallow film darkens its
      // supporting face, reaching half strength at 8 mm.
      const filmMm = tile.filmMl / mlPerMm;
      const shade = Math.max(moisture, filmMm / (filmMm + 8));
      if (!shade) continue;
      const [x, y, z] = surfaceCenter(this.#volume, tile.support);
      this.tiles.setMatrixAt(count, this.#matrix.makeTranslation(x, y + 0.001, z));
      this.tiles.setColorAt(count, this.#tone.setRGB(1 - 0.72 * shade, 1 - 0.56 * shade, 1 - 0.4 * shade));
      count++;
    }
    this.tiles.count = count;
    this.tiles.visible = count > 0;
    this.tiles.instanceMatrix.needsUpdate = true;
    if (this.tiles.instanceColor) this.tiles.instanceColor.needsUpdate = true;
    this.marker.visible = frame.probe.status === "ok";
    if (frame.probe.status === "ok") {
      this.marker.position.set(...surfaceCenter(this.#volume, frame.probe.sample.support));
      this.marker.position.y += frame.probe.sample.depthMm / 1000 + 0.005;
    }
  }

  clear(): void { this.tiles.count = 0; this.tiles.visible = false; this.marker.visible = false; }

  dispose(): void {
    this.clear();
    this.group.removeFromParent();
    this.tiles.dispose();
    this.tiles.geometry.dispose();
    this.tiles.material.dispose();
    this.marker.geometry.dispose();
    this.marker.material.dispose();
  }
}
