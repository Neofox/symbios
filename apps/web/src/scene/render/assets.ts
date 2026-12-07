import { type AssetDefinition, type AssetManifest, parse } from "@symbios/contracts";
import { type AnimationClip, BoxGeometry, Group, Mesh, MeshStandardMaterial, type Object3D } from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { voxelMaterial } from "./materials.ts";

/**
 * Loads the AssetManifest and the runtime GLBs it lists, and hands out cheap
 * instances (shared geometry and materials). Unknown or failed assets get a
 * visible placeholder so a missing export never hides an entity.
 */

export interface AssetTemplate {
  def: AssetDefinition | undefined;
  scene: Group;
  clips: AnimationClip[];
  placeholder: boolean;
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

  async loadManifest(): Promise<AssetManifest> {
    const res = await fetch(`${this.base}manifest.json`);
    if (!res.ok) throw new Error(`asset manifest: HTTP ${res.status}`);
    this.manifest = parse("AssetManifest", await res.json());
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
      return { def, scene: placeholder(def), clips: [], placeholder: true };
    }
    const url = this.base + def.runtime.path.replace(/^assets\/runtime\//, "");
    try {
      const gltf = await this.#loader.loadAsync(url);
      gltf.scene.traverse((o) => {
        if ((o as Mesh).isMesh) {
          const m = o as Mesh;
          m.material = voxelMaterial({ fx: m.geometry.getAttribute("_fx") !== undefined });
          m.castShadow = true;
          m.receiveShadow = true;
        }
      });
      return { def, scene: gltf.scene, clips: gltf.animations, placeholder: false };
    } catch (e) {
      this.warnings.push(`failed to load ${assetId}: ${(e as Error).message}`);
      return { def, scene: placeholder(def), clips: [], placeholder: true };
    }
  }

  /** Shared-geometry clone with independent transforms (no skinning in voxel assets). */
  static instantiate(t: AssetTemplate): Object3D {
    return t.scene.clone(true);
  }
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
