import { BufferAttribute, BufferGeometry, Group, Mesh, ShaderMaterial, Vector2, Vector3, type Object3D } from "three";
import { cellSurface, heightAt, type RampDir, type TerrainData } from "../terrain/terrain-data.ts";
import { TILES_PER_CELL, VOXELS_PER_METER } from "../terrain/terrain-mesher.ts";
import type { AssetLibrary } from "./assets.ts";

// Small patches conform to the same treads as the rendered terrain. Only the
// tiles beneath the boots and bench are drawn; cliffs cannot catch a floating decal.
class GroundPatch {
  readonly mesh: Mesh<BufferGeometry, ShaderMaterial>;
  readonly center = new Vector3();
  readonly positions: BufferAttribute;
  readonly span: number;
  readonly tile: number;
  readonly terrain: TerrainData;
  readonly ramps: Map<number, RampDir>;
  #lastX = NaN;
  #lastZ = NaN;

  constructor(t: TerrainData, ramps: Map<number, RampDir>, rx: number, rz: number) {
    this.terrain = t;
    this.ramps = ramps;
    this.tile = t.cellSizeMeters / TILES_PER_CELL;
    this.span = Math.ceil(Math.max(rx, rz) / this.tile);
    const n = (this.span * 2 + 1) ** 2;
    const geometry = new BufferGeometry();
    this.positions = new BufferAttribute(new Float32Array(n * 12), 3);
    geometry.setAttribute("position", this.positions);
    const indices = [];
    for (let i = 0; i < n * 4; i += 4) indices.push(i, i + 1, i + 2, i, i + 2, i + 3);
    geometry.setIndex(indices);
    this.mesh = new Mesh(geometry, new ShaderMaterial({
      uniforms: { center: { value: this.center }, extent: { value: new Vector2(rx, rz) } },
      vertexShader: `
        varying vec3 ground;
        void main() {
          ground = position;
          gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.);
        }`,
      fragmentShader: `
        uniform vec3 center;
        uniform vec2 extent;
        varying vec3 ground;
        void main() {
          float above = center.y - ground.y;
          float radius = length((ground.xz - center.xz) / extent);
          float contact = (1. - smoothstep(.12, 1., radius)) * (1. - smoothstep(.025, .33, above));
          if (above < -.14 || contact < .01) discard;
          gl_FragColor = vec4(.018, .015, .012, .36 * contact);
          #include <colorspace_fragment>
        }`,
      transparent: true, depthWrite: false, polygonOffset: true, polygonOffsetFactor: -1, polygonOffsetUnits: -1,
    }));
    this.mesh.name = "ground_contact";
    this.mesh.visible = false;
  }

  place(center: Vector3): void {
    this.center.copy(center);
    this.mesh.visible = true;
    const t = this.terrain;
    const tx = Math.floor((center.x - t.origin.x) / this.tile);
    const tz = Math.floor((center.z - t.origin.z) / this.tile);
    if (tx === this.#lastX && tz === this.#lastZ) return;
    this.#lastX = tx;
    this.#lastZ = tz;
    let i = 0;
    for (let z = tz - this.span; z <= tz + this.span; z++) {
      for (let x = tx - this.span; x <= tx + this.span; x++) {
        const x0 = t.origin.x + x * this.tile, z0 = t.origin.z + z * this.tile;
        let y = heightAt(t, x0 + this.tile / 2, z0 + this.tile / 2, this.ramps) + .002;
        if (z % 2 === 0 && cellSurface(t, Math.floor(x / TILES_PER_CELL), Math.floor(z / TILES_PER_CELL)) === "tilled") y += 1 / VOXELS_PER_METER;
        this.positions.setXYZ(i++, x0, y, z0);
        this.positions.setXYZ(i++, x0, y, z0 + this.tile);
        this.positions.setXYZ(i++, x0 + this.tile, y, z0 + this.tile);
        this.positions.setXYZ(i++, x0 + this.tile, y, z0);
      }
    }
    this.positions.needsUpdate = true;
    this.mesh.geometry.computeBoundingSphere();
  }

  dispose(): void {
    this.mesh.geometry.dispose();
    this.mesh.material.dispose();
  }
}

export class GroundContacts {
  readonly group = new Group();
  /** Two per creature, grown on demand; unused ones are hidden. */
  readonly #feet: GroundPatch[] = [];
  readonly #patches: GroundPatch[] = [];
  readonly #p = new Vector3();
  readonly #soles = new WeakMap<Object3D, (Object3D | undefined)[]>();
  readonly #terrain: TerrainData;
  readonly #ramps: Map<number, RampDir>;

  constructor(t: TerrainData, ramps: Map<number, RampDir>, lib: AssetLibrary) {
    this.#terrain = t;
    this.#ramps = ramps;
    for (const prop of t.props) {
      const feet = lib.definition(prop.assetId)?.attachmentPoints?.filter(a => a.name.startsWith("ground_contact_"));
      if (!feet?.length) continue;
      const yaw = prop.rotation * Math.PI / 2;
      for (const { position } of feet) {
        const patch = new GroundPatch(t, ramps, prop.rotation % 2 ? .53 : .31, prop.rotation % 2 ? .31 : .53);
        this.#p.set(prop.x + position.x * Math.cos(yaw) + position.z * Math.sin(yaw),
          (prop.y ?? heightAt(t, prop.x, prop.z, ramps)) + position.y,
          prop.z - position.x * Math.sin(yaw) + position.z * Math.cos(yaw));
        patch.place(this.#p);
        this.#patches.push(patch);
      }
    }
    this.group.add(...this.#patches.map(p => p.mesh));
  }

  /** Places a contact under each boot sole of every creature root given. */
  update(roots: readonly Object3D[]): void {
    let used = 0;
    for (const root of roots) {
      // The registry mounts the loaded asset underneath its stable entity root.
      const model = root.children[0];
      if (!model) continue;
      let soles = this.#soles.get(model);
      if (!soles) this.#soles.set(model, (soles = ["sole_l", "sole_r"].map((name) => model.getObjectByName(name))));
      for (const sole of soles) {
        if (!sole) continue;
        if (used === this.#feet.length) {
          const patch = new GroundPatch(this.#terrain, this.#ramps, .29, .29);
          this.#feet.push(patch);
          this.#patches.push(patch);
          this.group.add(patch.mesh);
        }
        this.#feet[used++]!.place(sole.getWorldPosition(this.#p));
      }
    }
    for (let i = used; i < this.#feet.length; i++) this.#feet[i]!.mesh.visible = false;
  }

  dispose(): void {
    for (const patch of this.#patches) patch.dispose();
    this.group.removeFromParent();
  }
}
