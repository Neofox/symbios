import type { Environment, PaintRow } from "@symbios/contracts";
import { Box3, BufferAttribute, BufferGeometry, Mesh, type Object3D } from "three";
import { hexToLinear, islandPalette } from "../voxel/palette.ts";
import { clothMaterial, clothWave } from "./materials.ts";
import { pictureGrid, PIGMENTS } from "./works.ts";

/**
 * What the wind moves on a placed object: the cloth of a flag, with the picture that a creature painted on
 * it, and the threads of a wind chime, a lantern and a kite. All of it is a pure function of the world's time and its wind, so it
 * stands still with a paused lab, and a late viewer sees what everybody sees.
 */

const TAU = Math.PI * 2, CALM = 0.34;
/** The three waves that run over a cloth: turns a second, and radians a metre away from its pole. */
const WAVES = [[0.55, 8.6], [0.93, 14.2], [0.21, 3.1]] as const;

/** Sets the waves of every flag to the moment, and tells how strong the wind is: from a third in a calm to 1. */
export function setWind(simMillis: number, env: Environment | undefined): number {
  const speed = env?.variables.find((v) => v.variable === "wind_speed")?.value ?? 3;
  const strength = Math.min(1, CALM + speed / 12);
  // The turns are counted here, where a day of seconds does not wear out the numbers as on the graphics card.
  WAVES.forEach(([turns, metres], i) => clothWave.uWaves.value[i]!.set((((simMillis / 1000) * turns) % 1) * TAU, metres));
  clothWave.uStrength.value = strength;
  return strength;
}

/** How far a thread hangs out of the plumb line, in radians about x and z. `way` tells one thread from the next. */
export function swayAt(simMillis: number, way: number, strength: number): readonly [x: number, z: number] {
  const s = simMillis / 1000, p = way * 1.7;
  const turn = (hz: number, off: number) => Math.sin(((s * hz + off) % 1) * TAU);
  return [0.05 * strength * (turn(0.31, p) + 0.5 * turn(0.83, p * 2)), strength * (0.035 + 0.075 * turn(0.42, p * 0.6) + 0.03 * turn(1.1, p))];
}

const THREAD = /^swing_\d+$/;

/** The threads of a model that hang freely. */
export function threadsOf(model: Object3D): Object3D[] {
  const threads: Object3D[] = [];
  model.traverse((o) => { if (THREAD.test(o.name)) threads.push(o); });
  return threads;
}

export function swing(threads: readonly Object3D[], simMillis: number, strength: number, kite = false): void {
  // A kite needs wind to rise. Its sail leans down in a calm, with its tail hanging straight beneath.
  const gust = kite ? Math.max(0, (strength - CALM) / (1 - CALM)) : strength;
  const lean = kite ? 0.35 * (1 - gust) : 0;
  threads.forEach((t, i) => {
    const [x, z] = swayAt(simMillis, i, gust);
    t.rotation.set(x + (i === 0 ? -lean : lean), 0, z);
  });
}

/** Half the cloth's thickness, and how far the paint stands out from it, in metres. */
const HALF = 0.011, PAINT = 0.009;
/** Pieces a side in which the cloth bends. No painted cell is in larger ones. */
const PIECES = 14;
const CLOTH = hexToLinear(islandPalette.get(islandPalette.index("cloth.cream")).hex);
const HEM = hexToLinear(islandPalette.get(islandPalette.index("trim.cream")).hex);

/** Where a picture of `across` by `down` cells lies on a cloth: as large as it fits, in the middle, with square cells. */
export function layOut(across: number, down: number, width: number, height: number): { cell: number; left: number; bottom: number } {
  const cell = Math.min(width / across, height / down);
  return { cell, left: (width - cell * across) / 2, bottom: (height - cell * down) / 2 };
}

/**
 * The flat cloth from its pole (x = 0) out, in the plane z = 0, painted on both sides. Whoever stands behind
 * it sees the picture the right way round too.
 */
export function flagGeometry(width: number, height: number, rows?: readonly PaintRow[]): BufferGeometry {
  const at: number[] = [], colours: number[] = [], index: number[] = [];
  const quad = (corners: readonly (readonly [number, number, number])[], colour: readonly number[]) => {
    const n = at.length / 3;
    for (const c of corners) {
      at.push(...c);
      colours.push(...colour);
    }
    index.push(n, n + 1, n + 2, n, n + 2, n + 3);
  };
  /** A rectangle on the front, or on the back, in pieces that can bend. */
  const patch = (x0: number, y0: number, x1: number, y1: number, z: number, colour: readonly number[]) => {
    const across = Math.max(1, Math.round((x1 - x0) / (width / PIECES))), up = Math.max(1, Math.round((y1 - y0) / (height / PIECES)));
    for (let i = 0; i < across; i++) for (let j = 0; j < up; j++) {
      const a = x0 + ((x1 - x0) * i) / across, b = x0 + ((x1 - x0) * (i + 1)) / across, c = y0 + ((y1 - y0) * j) / up, d = y0 + ((y1 - y0) * (j + 1)) / up;
      quad(z > 0 ? [[a, c, z], [b, c, z], [b, d, z], [a, d, z]] : [[b, c, z], [a, c, z], [a, d, z], [b, d, z]], colour);
    }
  };
  const hem = width / PIECES;
  for (const z of [HALF, -HALF]) {
    patch(0, 0, width - hem, height, z, CLOTH);
    patch(width - hem, 0, width, height, z, HEM);
  }
  for (let i = 0; i < PIECES; i++) {
    const a = (width * i) / PIECES, b = (width * (i + 1)) / PIECES, c = (height * i) / PIECES, d = (height * (i + 1)) / PIECES;
    quad([[a, height, HALF], [b, height, HALF], [b, height, -HALF], [a, height, -HALF]], CLOTH);
    quad([[a, 0, -HALF], [b, 0, -HALF], [b, 0, HALF], [a, 0, HALF]], CLOTH);
    quad([[width, c, HALF], [width, c, -HALF], [width, d, -HALF], [width, d, HALF]], HEM);
  }
  if (rows) {
    const grid = pictureGrid(rows), { cell, left, bottom } = layOut(grid.sx, grid.sy, width, height);
    for (let y = 0; y < grid.sy; y++) for (let x = 0; x < grid.sx; x++) {
      const pigment = grid.get(x, y, 0);
      if (!pigment) continue;
      const { linear } = PIGMENTS.get(pigment), up = bottom + y * cell;
      patch(left + x * cell, up, left + (x + 1) * cell, up + cell, HALF + PAINT, linear);
      const behind = width - left - (x + 1) * cell;
      patch(behind, up, behind + cell, up + cell, -HALF - PAINT, linear);
    }
  }
  const g = new BufferGeometry();
  g.setAttribute("position", new BufferAttribute(Float32Array.from(at), 3));
  g.setAttribute("color", new BufferAttribute(Float32Array.from(colours), 3));
  g.setIndex(index);
  return g;
}

/** The cloth of a flag. It hangs in the place of the model's stiff one. */
export class Flag {
  readonly mesh: Mesh;
  readonly #width: number;
  readonly #height: number;

  /** The flag of a model that has a pole and a cloth, or nothing. */
  static of(model: Object3D): Flag | undefined {
    const cloth = model.getObjectByName("pole") && model.getObjectByName("cloth");
    return cloth && new Flag(cloth);
  }

  private constructor(cloth: Object3D) {
    cloth.updateWorldMatrix(true, true);
    const box = new Box3().setFromObject(cloth);
    const { min, max } = box.applyMatrix4(cloth.matrixWorld.clone().invert());
    for (const stiff of [...cloth.children]) stiff.visible = false;
    if (cloth instanceof Mesh) cloth.visible = false;
    this.#width = max.x - min.x;
    this.#height = max.y - min.y;
    this.mesh = new Mesh(flagGeometry(this.#width, this.#height), clothMaterial());
    this.mesh.name = "flag";
    this.mesh.position.set(min.x, min.y, (min.z + max.z) / 2);
    this.mesh.castShadow = this.mesh.receiveShadow = true;
    cloth.add(this.mesh);
  }

  paint(rows: readonly PaintRow[] | undefined): void {
    this.mesh.geometry.dispose();
    this.mesh.geometry = flagGeometry(this.#width, this.#height, rows);
  }

  dispose(): void {
    this.mesh.geometry.dispose();
  }
}
