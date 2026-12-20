import type { BlockPos, BlockVolumeSpec, LabFrame, LabLayer, LabLayerPage, LabLayerTile, LabStart, LabSurface } from "@symbios/contracts";
import {
  Box3, type Camera, Color, Frustum, Group, InstancedMesh, Matrix4, Mesh, MeshBasicMaterial, MultiplyBlending,
  PlaneGeometry, type Ray, RingGeometry, Vector3,
} from "three";
import type { LabTransport, LayerArea } from "../stream/lab.ts";
import type { CameraView } from "./camera.ts";

type LayerSource = Pick<LabTransport, "frame" | "busy" | "probing" | "playing" | "destination" | "layerPending" |
  "requestLayer" | "cancelLayer" | "takeLayer">;

export const MISSING_LAYER_COLORS = { noSoil: "#7b718a", unknown: "#3b4656", outside: "#161d27" };

/** Use the same units, clipping points and sRGB interpolation on both runs and their legends. */
function scale(label: string, low: number, high: number, min: string, max: string, colors: string[]) {
  const stops = colors.map(c => new Color(c).convertLinearToSRGB());
  return {
    label, min, max, gradient: `linear-gradient(90deg, ${colors.join(", ")})`,
    paint(value: number, out: Color) {
      const t = Math.min(1, Math.max(0, (value - low) / (high - low))) * (stops.length - 1);
      const i = Math.min(stops.length - 2, Math.floor(t));
      out.lerpColors(stops[i]!, stops[i + 1]!, t - i).convertSRGBToLinear();
    },
  };
}

const water = ["#fff1bd", "#59c7d5", "#154da6"];
const heat = ["#3674c9", "#fff3bc", "#d34231"];
export const LAYER_LEGENDS = {
  light: scale("Light", 0, 1000, "0", "1,000 ‰", ["#2c245e", "#df8654", "#fff59c"]),
  air_temperature: scale("Air temperature", -20, 40, "≤ −20 °C", "≥ 40 °C", heat),
  soil_temperature: scale("Soil temperature", -20, 40, "≤ −20 °C", "≥ 40 °C", heat),
  precipitation: scale("Precipitation", 0, 40, "0", "≥ 40 mm/h", water),
  moisture: scale("Soil moisture", 0, 1000, "0", "1,000 ‰", water),
  depth: scale("Water depth", 0, 1000, "0", "≥ 1,000 mm", water),
  film: scale("Surface film", 0, 2000, "0", "≥ 2,000 mL", water),
  groundwater: scale("Groundwater", 0, 800000, "0", "≥ 800,000 mL", water),
  nutrients: scale("Available nutrients", 0, 160, "0", "≥ 160 units", ["#ffedb5", "#ee924b", "#972763"]),
  vegetation: scale("Stem occupancy", 0, 1, "Empty", "Stem", ["#f6d8a1", "#078658"]),
} satisfies Record<LabLayer, ReturnType<typeof scale>>;

export function layerReading(layer: LabLayer, tile: LabLayerTile): number | keyof typeof MISSING_LAYER_COLORS {
  if (tile.status !== "ok") return tile.status;
  const s = tile.sample!;
  switch (layer) {
    case "light": return s.lightPermille;
    case "air_temperature": case "precipitation": {
      const variable = layer === "air_temperature" ? layer : "precipitation_rate";
      const unit = layer === "air_temperature" ? "celsius" : "millimeters_per_hour";
      return tile.weather!.variables.find(v => v.variable === variable && v.unit === unit && v.freshness === "fresh")?.value ?? "unknown";
    }
    case "soil_temperature": return s.soil ? s.soil.temperatureDeciC / 10 : "noSoil";
    case "moisture": return s.soil?.moisturePermille ?? "noSoil";
    case "depth": return s.depthMm;
    case "film": return s.filmMl; // Already includes pending water.
    case "groundwater": return s.groundwaterMl;
    case "nutrients": return s.soil?.nutrients ?? "noSoil";
    case "vegetation": return tile.ownerId === undefined ? 0 : 1;
  }
}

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

// Map pages describe the snapshot independently of the selected support.
// updateLayer checks the run itself before reusing any pages.
function sameSnapshot(a: LabFrame | undefined, b: LabFrame): boolean {
  return a?.bundleId === b.bundleId && a.epoch === b.epoch && a.tick === b.tick && a.eventCursor === b.eventCursor;
}

/** Keep the fast local shading independent of the optional recording layer. */
export class FieldOverlay {
  readonly group = new Group();
  readonly tiles: InstancedMesh<PlaneGeometry, MeshBasicMaterial>;
  readonly marker: Mesh<RingGeometry, MeshBasicMaterial>;
  readonly #volume: BlockVolumeSpec;
  readonly #matrix = new Matrix4();
  readonly #tone = new Color();
  #frame: LabFrame | undefined;
  #layer: LabLayer | undefined;
  #sliceY: number | undefined;
  #source: LayerSource | undefined;
  #generation = 0;
  #pages: LayerArea[] = [];
  #next = 0;
  #columns = 0;
  #missing = { noSoil: 0, unknown: 0, outside: 0 };
  readonly #viewProjection = new Matrix4();
  readonly #frustum = new Frustum();
  readonly #bounds = new Box3();
  #extent: string | undefined;
  layerStatus = "";
  layerTiles: InstancedMesh<PlaneGeometry, MeshBasicMaterial> | undefined;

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
    this.marker.renderOrder = 3;
    this.group.add(this.tiles, this.marker);
    this.clear();
  }

  apply(frame: LabFrame): void {
    if (!sameSnapshot(this.#frame, frame)) this.#clearLayer();
    this.#frame = frame;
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
    this.tiles.visible = !this.#layer && count > 0;
    this.tiles.instanceMatrix.needsUpdate = true;
    if (this.tiles.instanceColor) this.tiles.instanceColor.needsUpdate = true;
    this.marker.visible = frame.probe.status === "ok" &&
      (this.#sliceY === undefined || frame.probe.sample.support.y === this.#sliceY);
    this.marker.material.depthTest = this.#sliceY === undefined;
    if (frame.probe.status === "ok") {
      this.marker.position.set(...surfaceCenter(this.#volume, frame.probe.sample.support));
      this.marker.position.y += (this.#sliceY === undefined ? frame.probe.sample.depthMm / 1000 : 0) + 0.005;
    }
  }

  get sliceY() { return this.#sliceY; }

  /** Picking a slice through a bridge must select the requested support, even under its deck. */
  sliceSupport(ray: Ray): BlockPos | undefined {
    const y = this.#sliceY;
    if (y === undefined || ray.direction.y === 0) return;
    const { origin, blockMeters: b, size } = this.#volume;
    const distance = (origin.y + (y + 1) * b - ray.origin.y) / ray.direction.y;
    if (distance < 0) return;
    const point = ray.at(distance, new Vector3());
    const x = Math.floor((point.x - origin.x) / b), z = Math.floor((point.z - origin.z) / b);
    if (x >= 0 && x < size.x && z >= 0 && z < size.z) return { x, y, z };
  }

  setLayer(layer: LabLayer | undefined, y?: number): void {
    if (!layer) y = undefined;
    if (layer === this.#layer && y === this.#sliceY) return;
    this.#clearLayer();
    this.#layer = layer;
    this.#sliceY = y;
    if (this.#frame) this.apply(this.#frame);
    this.layerStatus = layer ? "Waiting for layer" : "";
  }

  get layerReady(): boolean {
    return !this.#layer || (this.#extent !== undefined && this.#next === this.#pages.length);
  }

  updateLayer(run: LayerSource, camera: Camera): void {
    if (!this.#layer) return;
    if (this.#source && this.#source !== run) this.#clearLayer();
    if (run.probing && !run.playing && run.destination === undefined) return;
    if (!this.#frame || !sameSnapshot(run.frame, this.#frame) || run.playing || run.busy || run.destination !== undefined) {
      if (this.#source) this.#clearLayer();
      this.layerStatus = run.playing ? "Pause to inspect this layer" : "Waiting for the verified frame";
      return;
    }
    this.#viewport(camera, this.#layer);
    this.#source = run;
    const page = run.takeLayer();
    if (page && page.request.generation === this.#generation) {
      this.#paint(page);
      this.#next++;
    }
    const area = this.#pages[this.#next];
    if (area && !run.layerPending) run.requestLayer(area);
  }

  /** Page at 16 × 16 column granularity. A top surface can lie anywhere in
   * the column. A slice has one exact elevation. Reuse the viewport until
   * its visible page set changes, including during camera easing. */
  #viewport(camera: Camera, layer: LabLayer): void {
    camera.updateMatrixWorld();
    const matrix = this.#matrix.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse);
    if (this.#extent !== undefined && this.#viewProjection.equals(matrix)) return;
    this.#frustum.setFromProjectionMatrix(this.#viewProjection.copy(matrix));
    const { origin, size, blockMeters: b } = this.#volume;
    const y = this.#sliceY;
    const pages: LayerArea[] = [];
    const box = this.#bounds;
    for (let z = 0; z < size.z; z += 16) for (let x = 0; x < size.x; x += 16) {
      const width = Math.min(16, size.x - x), depth = Math.min(16, size.z - z);
      box.min.set(origin.x + x * b, origin.y + (y === undefined ? 0 : y + 1) * b, origin.z + z * b);
      box.max.set(box.min.x + width * b, y === undefined ? origin.y + size.y * b : box.min.y, box.min.z + depth * b);
      if (this.#frustum.intersectsBox(box)) {
        pages.push({ layer, generation: this.#generation + 1, x, z, width, depth, ...(y === undefined ? {} : { y }) });
      }
    }
    const extent = pages.map(p => p.z * size.x + p.x).join(",");
    if (extent === this.#extent) return;
    this.#clearLayer();
    this.#generation++;
    this.#extent = extent;
    // The selected support is often in the middle of a large map. Paint
    // its neighbourhood first without retaining data from a previous view.
    const probe = this.#frame!.probe;
    const bed = probe.status === "ok" ? probe.sample.support : probe.support;
    const distance = (p: LayerArea) => (p.x + p.width / 2 - bed.x) ** 2 + (p.z + p.depth / 2 - bed.z) ** 2;
    pages.sort((a, b) => distance(a) - distance(b));
    this.#pages = pages;
    this.#columns = pages.reduce((sum, p) => sum + p.width * p.depth, 0);
    this.layerStatus = this.#columns ? `0 / ${this.#columns} columns` : "Outside map";
  }

  #paint({ request, tiles }: LabLayerPage): void {
    let mesh = this.layerTiles;
    if (!mesh) {
      const b = this.#volume.blockMeters * 0.98;
      // Exact-height slices are drawn through occluders. Top surfaces follow the waterline.
      mesh = this.layerTiles = new InstancedMesh(new PlaneGeometry(b, b).rotateX(-Math.PI / 2),
        new MeshBasicMaterial({ transparent: true, opacity: 0.8, depthTest: request.y === undefined,
          depthWrite: false, toneMapped: false, fog: false }), this.#columns);
      mesh.frustumCulled = false;
      mesh.count = 0;
      mesh.renderOrder = 2; // Above transparent water, under the probe marker.
      this.group.add(mesh);
    }
    const first = mesh.count;
    for (const tile of tiles) {
      const value = layerReading(request.layer, tile);
      if (typeof value === "number") LAYER_LEGENDS[request.layer].paint(value, this.#tone);
      else {
        this.#missing[value]++;
        this.#tone.set(MISSING_LAYER_COLORS[value]);
      }
      const support = tile.sample?.support ?? { x: tile.x, y: request.y ?? 0, z: tile.z };
      const [x, y, z] = surfaceCenter(this.#volume, support);
      const waterline = request.y === undefined ? (tile.sample?.depthMm ?? 0) / 1000 : 0;
      mesh.setMatrixAt(mesh.count, this.#matrix.makeTranslation(x, y + waterline + 0.003, z));
      mesh.setColorAt(mesh.count++, this.#tone);
    }
    mesh.instanceMatrix.addUpdateRange(first * 16, tiles.length * 16);
    mesh.instanceMatrix.needsUpdate = true;
    mesh.instanceColor!.addUpdateRange(first * 3, tiles.length * 3);
    mesh.instanceColor!.needsUpdate = true;
    const { noSoil, unknown, outside } = this.#missing;
    this.layerStatus = [`${mesh.count} / ${this.#columns} columns`, noSoil && `${noSoil} no soil`,
      unknown && `${unknown} unknown`, outside && `${outside} outside`].filter(Boolean).join(" · ");
  }

  #clearLayer(): void {
    this.#source?.cancelLayer();
    this.#source = undefined;
    this.#pages = [];
    this.#next = 0;
    this.#missing = { noSoil: 0, unknown: 0, outside: 0 };
    this.#extent = undefined;
    this.layerStatus = "";
    const mesh = this.layerTiles;
    if (mesh) {
      mesh.removeFromParent();
      mesh.dispose();
      mesh.geometry.dispose();
      mesh.material.dispose();
      this.layerTiles = undefined;
    }
  }

  clear(): void {
    this.#clearLayer();
    this.#frame = undefined;
    this.tiles.count = 0;
    this.tiles.visible = false;
    this.marker.visible = false;
  }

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
