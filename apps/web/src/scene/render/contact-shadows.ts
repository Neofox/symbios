import type { StaticProp } from "@symbios/contracts";
import { BufferAttribute, BufferGeometry, Group, Mesh, ShaderMaterial, Vector2, Vector3, type Object3D } from "three";
import type { Ground } from "../blocks/ground.ts";
import type { AssetLibrary } from "./assets.ts";

/** Metres above a contact's centre at which block support still receives it (the shader's own cut). */
const REACH_ABOVE = 0.14;
/** Lift off the block top, against z-fighting. */
const LIFT = 0.002;

// Small patches lie on the same block tops as the rendered terrain. Only the blocks beneath the
// boots and bench are drawn, each at the support found near the contact's own elevation, so a
// boot under a bridge darkens the ground below it, not the deck, and cliffs cannot catch a
// floating decal.
class GroundPatch {
  readonly mesh: Mesh<BufferGeometry, ShaderMaterial>;
  readonly center = new Vector3();
  readonly positions: BufferAttribute;
  readonly span: number;
  readonly tile: number;
  #key = "";

  constructor(tile: number, rx: number, rz: number) {
    this.tile = tile;
    this.span = Math.ceil(Math.max(rx, rz) / tile);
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

  place(center: Vector3, ground: Ground, generation: number): void {
    this.center.copy(center);
    this.mesh.visible = true;
    const o = ground.store.volume.origin;
    const tx = Math.floor((center.x - o.x) / this.tile);
    const tz = Math.floor((center.z - o.z) / this.tile);
    // The probe height matters too: the same column holds the ground and a deck above it.
    const key = `${generation}:${tx}:${tz}:${Math.round(center.y * 64)}`;
    if (key === this.#key) return;
    this.#key = key;
    const probe = center.y + REACH_ABOVE;
    let i = 0;
    for (let z = tz - this.span; z <= tz + this.span; z++) {
      for (let x = tx - this.span; x <= tx + this.span; x++) {
        const x0 = o.x + x * this.tile, z0 = o.z + z * this.tile;
        const top = ground.supportBelow(x0 + this.tile / 2, probe, z0 + this.tile / 2)?.topY;
        // No support within reach: sink the tile out of the shader's range.
        const y = top === undefined ? center.y - 1 : top + LIFT;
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

/**
 * Contact shadows under the potting bench's trestles and every creature's boot soles, laid on
 * the verified block world (Ground). Nothing is drawn until a ground is set; a new ground (a new
 * baseline or a reload) rebuilds the static contacts and re-projects the feet.
 */
export class GroundContacts {
  readonly group = new Group();
  /** Two per creature, grown on demand; unused ones are hidden. */
  #feet: GroundPatch[] = [];
  #statics: GroundPatch[] = [];
  readonly #p = new Vector3();
  readonly #soles = new WeakMap<Object3D, (Object3D | undefined)[]>();
  readonly #lib: AssetLibrary;
  #ground: Ground | undefined;
  #generation = 0;

  constructor(lib: AssetLibrary) {
    this.#lib = lib;
    this.group.name = "ground_contacts";
  }

  /** Lays the static contacts of `props` on `ground`, and re-projects the boot contacts. */
  setGround(ground: Ground | undefined, props: readonly StaticProp[]): void {
    this.#ground = ground;
    this.#generation++;
    for (const patch of [...this.#statics, ...this.#feet]) {
      this.group.remove(patch.mesh);
      patch.dispose();
    }
    this.#statics = [];
    this.#feet = [];
    if (ground === undefined) return;
    const tile = ground.store.volume.blockMeters;
    for (const prop of props) {
      const feet = this.#lib.definition(prop.assetId)?.attachmentPoints?.filter((a) => a.name.startsWith("ground_contact_"));
      if (!feet?.length) continue;
      const yaw = (prop.rotation * Math.PI) / 2;
      for (const { position } of feet) {
        const patch = new GroundPatch(tile, prop.rotation % 2 ? 0.53 : 0.31, prop.rotation % 2 ? 0.31 : 0.53);
        this.#p.set(
          prop.x + position.x * Math.cos(yaw) + position.z * Math.sin(yaw),
          prop.y + position.y,
          prop.z - position.x * Math.sin(yaw) + position.z * Math.cos(yaw),
        );
        patch.place(this.#p, ground, this.#generation);
        this.#statics.push(patch);
      }
    }
    if (this.#statics.length) this.group.add(...this.#statics.map((p) => p.mesh));
  }

  /** Places a contact under each boot sole of every creature root given. */
  update(roots: readonly Object3D[]): void {
    const ground = this.#ground;
    let used = 0;
    if (ground !== undefined) {
      for (const root of roots) {
        // The registry mounts the loaded asset underneath its stable entity root.
        const model = root.children[0];
        if (!model) continue;
        let soles = this.#soles.get(model);
        if (!soles) this.#soles.set(model, (soles = ["sole_l", "sole_r"].map((name) => model.getObjectByName(name))));
        for (const sole of soles) {
          if (!sole) continue;
          if (used === this.#feet.length) {
            const patch = new GroundPatch(ground.store.volume.blockMeters, 0.29, 0.29);
            this.#feet.push(patch);
            this.group.add(patch.mesh);
          }
          this.#feet[used++]!.place(sole.getWorldPosition(this.#p), ground, this.#generation);
        }
      }
    }
    for (let i = used; i < this.#feet.length; i++) this.#feet[i]!.mesh.visible = false;
  }

  dispose(): void {
    for (const patch of [...this.#statics, ...this.#feet]) patch.dispose();
    this.#statics = [];
    this.#feet = [];
    this.group.removeFromParent();
  }
}
