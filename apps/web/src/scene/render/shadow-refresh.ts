import type { CameraView } from "./camera.ts";

type Direction = readonly [number, number, number];

const MAX_CACHE_MS = 2000;

/** Whether an animal at (x, z) is near enough to what the view looks at for its moving shadow to be seen. */
export function shadowSeen(x: number, z: number, { target, height }: CameraView): boolean {
  return Math.hypot(x - target[0], z - target[2]) < Math.max(10, height * 1.2);
}

/** Schedules the island's directional shadow pass using the last map actually drawn. */
export class ShadowRefresh {
  #dirty = true;
  #vegetation: number | undefined;
  #lastMs = 0;
  #animated = false;
  readonly #view: CameraView = { target: [0, 0, 0], yaw: 0, pitch: 0, height: 0, perspective: false };
  readonly #sun: [number, number, number] = [0, 0, 0];

  /** Product or condition edits may leave every visible caster unchanged. */
  vegetation(revision: number | undefined): void {
    if (revision !== this.#vegetation) this.invalidate();
    this.#vegetation = revision;
  }

  /** A caster, its visibility, the viewport or the upstream scene changed. */
  invalidate(): void {
    this.#dirty = true;
  }

  /** Call after updating the view and casters, immediately before rendering. */
  shouldRefresh(nowMs: number, view: CameraView, sun: Direction, animatedCasterInView: boolean): boolean {
    // Roughly 30 Hz for a creature close-up, 10 Hz around home, 2 Hz across the island.
    const interval = animatedCasterInView ? Math.max(1000 / 30, Math.min(500, view.height * 2)) : MAX_CACHE_MS;
    const elapsed = nowMs - this.#lastMs;
    if (!this.#dirty && elapsed >= 0 && elapsed < interval && this.#animated === animatedCasterInView && this.#matches(view, sun)) return false;

    this.#dirty = false;
    this.#lastMs = nowMs;
    this.#animated = animatedCasterInView;
    this.#view.yaw = view.yaw;
    this.#view.pitch = view.pitch;
    this.#view.height = view.height;
    this.#view.perspective = view.perspective;
    for (let i = 0; i < 3; i++) {
      this.#view.target[i] = view.target[i]!;
      this.#sun[i] = sun[i]!;
    }
    return true;
  }

  #matches(view: CameraView, sun: Direction): boolean {
    const last = this.#view;
    // Orbit and projection can reveal a new batch of culled casters even with a fixed target.
    if (view.perspective !== last.perspective || Math.abs(view.yaw - last.yaw) > 0.004 || Math.abs(view.pitch - last.pitch) > 0.004) return false;
    if (Math.abs(view.height - last.height) > last.height * 0.002) return false;
    const panTolerance = Math.max(1 / 64, last.height * 0.001);
    for (let i = 0; i < 3; i++) {
      if (Math.abs(view.target[i]! - last.target[i]!) > panTolerance || Math.abs(sun[i]! - this.#sun[i]!) > 0.002) return false;
    }
    return true;
  }
}
