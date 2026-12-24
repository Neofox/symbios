import { BufferAttribute, BufferGeometry, Color, DynamicDrawUsage, Group, InstancedMesh, MathUtils, MeshBasicMaterial, Object3D, type Vector3 } from "three";
import { type Playing, type Sound, soundsOf } from "../tune.ts";
import { VoxelGrid } from "../voxel/grid.ts";
import { meshVoxels } from "../voxel/mesher.ts";
import { buildPalette } from "../voxel/palette.ts";

/**
 * The notes that float up from a flute or a drum, small voxel ones, each as its tone begins. So the melody can
 * be seen with the sound off too. Each tone has its own colour. They are no part of the island, so its
 * light does not touch them: they are as clear in the shade and at night.
 */

const GLYPHS = [
  ["..#..", "..##.", "..#.#", "..#..", "###..", "###.."],
  ["..#####", "..#...#", "..#...#", "###.###", "###.###"],
] as const;
const VOXEL = 0.03;
/** At most this many of one glyph are in the air. */
export const MOST = 12;
const LIFE = 2.6;
const RISE = 0.95;
/** A tone that began longer ago than this, in milliseconds, is not shown any more: a late viewer sees only the new ones. */
const FRESH = 400;
/** One colour for every two half tones of the octave. */
const COLOURS = ["#f3d24c", "#f0a052", "#ec8fb0", "#b79ae6", "#8cc4ee", "#a5d67f"].map((hex) => new Color(hex));
const WHITE = buildPalette({ paletteId: "palette.note", version: 1, colors: [{ name: "note", hex: "#ffffff" }] });

function glyphGeometry(rows: readonly string[]): BufferGeometry {
  const grid = new VoxelGrid(rows[0]!.length, rows.length, 1);
  rows.forEach((row, y) => [...row].forEach((c, x) => c === "#" && grid.set(x, rows.length - 1 - y, 0, 1)));
  const { positions, colors, indices } = meshVoxels(grid, WHITE, { voxelSize: VOXEL, pivotVoxel: [grid.sx / 2, grid.sy / 2, 0.5] });
  const g = new BufferGeometry();
  g.setAttribute("position", new BufferAttribute(positions, 3));
  g.setAttribute("color", new BufferAttribute(colors, 3));
  g.setIndex(new BufferAttribute(indices, 1));
  return g;
}

interface Flying {
  x: number;
  y: number;
  z: number;
  age: number;
  /** Which way it drifts and sways. */
  way: number;
  colour: Color;
}

export class FloatingNotes {
  readonly group = new Group();
  readonly #meshes: InstancedMesh[];
  readonly #material = new MeshBasicMaterial({ vertexColors: true, fog: false });
  readonly #flying: Flying[][] = GLYPHS.map(() => []);
  readonly #tunes = new Map<string, { key: string; sounds: Sound[]; next: number }>();
  readonly #pose = new Object3D();
  /** Without it a note appears over the player and fades there. */
  readonly #drifts: boolean;
  #count = 0;

  constructor(drifts = true) {
    this.#drifts = drifts;
    this.group.name = "notes";
    this.#meshes = GLYPHS.map((rows) => {
      const mesh = new InstancedMesh(glyphGeometry(rows), this.#material, MOST);
      mesh.instanceMatrix.setUsage(DynamicDrawUsage);
      mesh.setColorAt(0, COLOURS[0]!);
      mesh.count = 0;
      mesh.visible = false;
      // They move, and are few.
      mesh.frustumCulled = false;
      this.group.add(mesh);
      return mesh;
    });
  }

  /** How many are in the air. */
  get size(): number {
    return this.#flying.reduce((n, f) => n + f.length, 0);
  }

  /** Lets go of a note at the instrument's `end` for each tone of `id`'s tune that began since the last look. */
  follow(id: string, playing: Playing | undefined, end: Vector3 | undefined): void {
    if (!playing) {
      this.#tunes.delete(id);
      return;
    }
    let t = this.#tunes.get(id);
    if (t?.key !== playing.key) this.#tunes.set(id, (t = { key: playing.key, sounds: soundsOf(playing.tune), next: 0 }));
    for (let s = t.sounds[t.next]; s && s.from <= playing.at; s = t.sounds[++t.next]) {
      if (end && playing.at - s.from < FRESH) this.#release(s.pitch, end);
    }
  }

  #release(pitch: number, { x, y, z }: Vector3): void {
    const n = this.#count++;
    const flying = this.#flying[n % 3 === 2 ? 1 : 0]!;
    if (flying.length === MOST) flying.shift();
    flying.push({ x, y, z, age: 0, way: n * 2.4, colour: COLOURS[Math.floor((pitch % 12) / 2)]! });
  }

  /** Moves them on, turned to the camera. */
  update(dt: number, yaw: number): void {
    const o = this.#pose;
    this.#meshes.forEach((mesh, i) => {
      const flying = this.#flying[i]!;
      for (const f of flying) f.age += dt;
      while (flying[0] && flying[0].age >= LIFE) flying.shift();
      flying.forEach((f, k) => {
        const t = f.age / LIFE, drift = this.#drifts ? 1 : 0;
        const out = 0.28 * t * drift, sway = Math.sin(f.age * 2.6 + f.way) * 0.07 * drift;
        o.position.set(f.x + Math.sin(f.way) * out + Math.cos(yaw) * sway, f.y + 0.1 + (this.#drifts ? RISE * t * (1.25 - 0.25 * t) : 0.55), f.z + Math.cos(f.way) * out - Math.sin(yaw) * sway);
        o.rotation.set(0, yaw, Math.sin(f.age * 2.1 + f.way) * 0.22 * drift, "YXZ");
        o.scale.setScalar(MathUtils.smoothstep(f.age, 0, 0.18) * (1 - MathUtils.smoothstep(t, 0.72, 1)) || 1e-4);
        o.updateMatrix();
        mesh.setMatrixAt(k, o.matrix);
        mesh.setColorAt(k, f.colour);
      });
      mesh.count = flying.length;
      mesh.visible = flying.length > 0;
      if (!mesh.visible) return;
      mesh.instanceMatrix.needsUpdate = true;
      mesh.instanceColor!.needsUpdate = true;
    });
  }

  dispose(): void {
    this.#material.dispose();
    for (const mesh of this.#meshes) {
      mesh.geometry.dispose();
      mesh.dispose();
    }
  }
}
