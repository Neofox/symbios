import { type AssetDefinition, type AssetManifest, parse } from "@symbios/contracts";
import { type AnimationClip, BoxGeometry, type BufferGeometry, Group, type Material, type Matrix4, Mesh, MeshStandardMaterial, type Object3D } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { glassMaterial, isGlass, voxelMaterial } from "./materials.ts";

/**
 * Loads the AssetManifest and the runtime GLBs it lists, and hands out cheap
 * instances (shared geometry and materials). Unknown or failed assets get a
 * visible placeholder so a missing export never hides an entity.
 */

/** One drawable piece of an asset, with its transform relative to the asset pivot. */
export interface AssetPiece {
  name: string;
  geometry: BufferGeometry;
  material: Material;
  matrix: Matrix4;
}

export interface AssetTemplate {
  def: AssetDefinition | undefined;
  scene: Group;
  clips: AnimationClip[];
  placeholder: boolean;
  /**
   * Pieces per level of detail: 1 is full resolution, 2 and 4 the baked
   * `__lod<f>` downsamples (flora and props). The LOD nodes are removed from
   * `scene`, so clones never draw them.
   */
  levels: Map<number, AssetPiece[]>;
}

/** Gives a loaded mesh its look. Light passes through a part named `glass` or `tinted`, and so does the eye; its mesh hangs under its joint. */
export function drawAsVoxels(m: Mesh, steadyShadow = false): void {
  const part = m.parent?.name, glass = isGlass(part);
  m.material = glass ? glassMaterial(part) : voxelMaterial({ fx: m.geometry.getAttribute("_fx") !== undefined, steadyShadow });
  m.castShadow = !glass;
  m.receiveShadow = true;
}

export class AssetLibrary {
  readonly base: string;
  manifest: AssetManifest | undefined;
  readonly #defs = new Map<string, AssetDefinition>();
  readonly #loading = new Map<string, Promise<AssetTemplate>>();
  readonly #loader = new GLTFLoader();
  readonly warnings: string[] = [];

  constructor(base: string) {
    this.base = base.endsWith("/") ? base : `${base}/`;
  }

  async loadManifest(supplied?: AssetManifest): Promise<AssetManifest> {
    if (supplied) {
      this.manifest = supplied;
    } else {
      const res = await fetch(`${this.base}manifest.json`);
      if (!res.ok) throw new Error(`asset manifest: HTTP ${res.status}`);
      this.manifest = parse("AssetManifest", await res.json());
    }
    for (const a of this.manifest.assets) this.#defs.set(a.assetId, a);
    return this.manifest;
  }

  definition(assetId: string): AssetDefinition | undefined {
    return this.#defs.get(assetId);
  }

  get(assetId: string): Promise<AssetTemplate> {
    let p = this.#loading.get(assetId);
    if (!p) {
      p = this.#load(assetId);
      this.#loading.set(assetId, p);
    }
    return p;
  }

  async #load(assetId: string): Promise<AssetTemplate> {
    const def = this.#defs.get(assetId);
    if (!def?.runtime) {
      this.warnings.push(`no runtime export for ${assetId}; showing a placeholder`);
      const scene = placeholder(def);
      return { def, scene, clips: [], placeholder: true, levels: piecesOf(scene) };
    }
    const url = this.base + def.runtime.path.replace(/^assets\/runtime\//, "");
    try {
      const gltf = await this.#loader.loadAsync(url);
      gltf.scene.traverse((o) => {
        if ((o as Mesh).isMesh) {
          drawAsVoxels(o as Mesh, assetId === "landmark.lighthouse");
        }
      });
      return { def, scene: gltf.scene, clips: gltf.animations, placeholder: false, levels: piecesOf(gltf.scene) };
    } catch (e) {
      this.warnings.push(`failed to load ${assetId}: ${(e as Error).message}`);
      const scene = placeholder(def);
      return { def, scene, clips: [], placeholder: true, levels: piecesOf(scene) };
    }
  }

  /** Shared-geometry clone with independent transforms (no skinning in voxel assets). */
  static instantiate(t: AssetTemplate): Object3D {
    return t.scene.clone(true);
  }
}

/** Splits a loaded asset into pieces per level of detail and detaches the LOD nodes. */
function piecesOf(scene: Group): Map<number, AssetPiece[]> {
  scene.updateMatrixWorld(true);
  const levels = new Map<number, AssetPiece[]>();
  const lodNodes: Object3D[] = [];
  scene.traverse((o) => {
    const m = /__lod(\d+)$/.exec(o.name);
    if (m) lodNodes.push(o);
  });
  const add = (level: number, mesh: Mesh) => {
    const list = levels.get(level) ?? [];
    list.push({ name: mesh.name, geometry: mesh.geometry, material: mesh.material as Material, matrix: mesh.matrixWorld.clone() });
    levels.set(level, list);
  };
  for (const n of lodNodes) {
    const level = Number(/__lod(\d+)$/.exec(n.name)![1]);
    n.traverse((o) => {
      if ((o as Mesh).isMesh) add(level, o as Mesh);
    });
    n.removeFromParent();
  }
  scene.traverse((o) => {
    if ((o as Mesh).isMesh) add(1, o as Mesh);
  });
  return levels;
}

const placeholderMaterial = new MeshStandardMaterial({ color: 0xd04fd0, roughness: 0.8, transparent: true, opacity: 0.75 });

function placeholder(def: AssetDefinition | undefined): Group {
  const g = new Group();
  const min = def?.boundsMeters.min ?? { x: -0.4, y: 0, z: -0.4 };
  const max = def?.boundsMeters.max ?? { x: 0.4, y: 0.8, z: 0.4 };
  const box = new Mesh(new BoxGeometry(max.x - min.x, max.y - min.y, max.z - min.z), placeholderMaterial);
  box.position.set((min.x + max.x) / 2, (min.y + max.y) / 2, (min.z + max.z) / 2);
  box.castShadow = true;
  box.name = "placeholder";
  g.add(box);
  return g;
}
