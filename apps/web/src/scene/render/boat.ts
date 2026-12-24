import { MathUtils, type Object3D } from "three";
import type { Ground } from "../blocks/ground.ts";

/**
 * A landing, or the same path back out. The server puts the boat straight on the sand with its stern
 * toward the sea. Only the model moves, in local metres from that fixed spot. The bow points along +X.
 */
const DURATION = 4200, TRAVEL = 8, HALF_LENGTH = 1.5, DRAUGHT = 0.14;

export class Passage {
  readonly #start: number;
  readonly #shore: number;
  readonly #drop: number;
  readonly #out: boolean;

  constructor(root: Object3D, ground: Ground | undefined, start: number, out: boolean) {
    this.#start = start;
    this.#out = out;
    this.#shore = HALF_LENGTH;
    this.#drop = 0;
    const sea = ground?.store.water.find((b) => b.kind === "sea");
    if (!ground || !sea) return;
    const { x, y, z } = root.position, { origin, blockMeters: block } = ground.store.volume;
    const level = sea.levelMm / 1000;
    const layer = Math.ceil((level - origin.y) / block) - 1;
    for (let d = HALF_LENGTH; d < TRAVEL; d += block) {
      const mid = d + block / 2;
      const bx = Math.floor((x - mid * Math.cos(root.rotation.y) - origin.x) / block);
      const bz = Math.floor((z + mid * Math.sin(root.rotation.y) - origin.z) / block);
      if (ground.waterAtCell({ x: bx, y: layer, z: bz })?.id === sea.id) {
        this.#shore = d;
        this.#drop = y - level + DRAUGHT;
        break;
      }
    }
  }

  /** Returns the share still in sight. On its way out the model fades before it disappears. */
  draw(model: Object3D, now: number): number {
    const time = MathUtils.clamp((now - this.#start) / DURATION, 0, 1);
    const away = this.#out ? time : 1 - time;
    const distance = TRAVEL * away ** 1.65;
    const afloat = MathUtils.smoothstep(distance, this.#shore - HALF_LENGTH, this.#shore + HALF_LENGTH);
    const wave = now * 0.004;
    model.position.set(-distance, afloat * (0.045 * Math.sin(wave) - this.#drop), 0);
    const beach = 4 * afloat * (1 - afloat);
    model.rotation.set(0.065 * afloat * Math.sin(wave * 1.4), 0, 0.03 * afloat * Math.cos(wave) + beach * Math.atan(this.#drop / (2 * HALF_LENGTH)));
    return 1 - MathUtils.smoothstep(away, 0.8, 1);
  }

  finished(now: number): boolean {
    return now >= this.#start + DURATION;
  }
}
