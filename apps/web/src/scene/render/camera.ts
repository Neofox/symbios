import { MathUtils, OrthographicCamera, PerspectiveCamera, Vector3 } from "three";

/**
 * Observer camera (architecture §5): an elevated perspective three-quarter
 * view by default (an orthographic "map" view is one bookmark away), close-ups, follow, bookmarks and a slow
 * cinematic drift. No player control: the camera only looks.
 *
 * yaw 0 puts the camera on the +Z (south) side looking north (ADR 0003).
 * Every change eases toward its goal, so inputs never snap the view.
 */

export interface CameraView {
  target: [number, number, number];
  yaw: number;
  pitch: number;
  /** World metres visible along the shorter viewport axis at the target. */
  height: number;
  perspective: boolean;
}

/** Keys 1–9 select the first nine, in this order. */
export const BOOKMARKS: Record<string, CameraView> = {
  island: { target: [-2, 4, 10], yaw: 0.62, pitch: 0.8, height: 235, perspective: true },
  home: { target: [-1, 7, 0], yaw: 0.62, pitch: 0.78, height: 46, perspective: true },
  creature: { target: [0, 6.5, 2], yaw: 0.45, pitch: 0.48, height: 4.2, perspective: true },
  cottage: { target: [-10, 8.3, 11.5], yaw: -2.49, pitch: 0.67, height: 12.5, perspective: true },
  lake: { target: [50, 6, -42], yaw: 0.5, pitch: 0.6, height: 42, perspective: true },
  spine: { target: [-14, 13, -80], yaw: 0.3, pitch: 0.5, height: 75, perspective: true },
  cove: { target: [14, 1, 100], yaw: 0.9, pitch: 0.55, height: 36, perspective: true },
  birch: { target: [-56, 5.5, 48], yaw: 0.7, pitch: 0.6, height: 40, perspective: true },
  map: { target: [0, 6, 0], yaw: 0.62, pitch: 1.1, height: 250, perspective: false },
  bank: { target: [13.5, 3.3, 5.85], yaw: -0.85, pitch: 0.29, height: 3.2, perspective: true },
  pond: { target: [17.5, 3.1, 7.5], yaw: 0.25, pitch: 0.62, height: 12, perspective: true },
  garden: { target: [3.25, 5.7, 9.25], yaw: -0.35, pitch: 0.66, height: 9, perspective: true },
  meadow: { target: [-23, 7, -3.5], yaw: 0.6, pitch: 0.45, height: 17, perspective: true },
  hens: { target: [-16.3, 6.7, 11], yaw: -0.9, pitch: 0.4, height: 6, perspective: true },
  hive: { target: [77.23, 6.83, 43], yaw: 0.12, pitch: 0.22, height: 3.7, perspective: true },
  glade: { target: [-78, 9, -22], yaw: 0.4, pitch: 0.7, height: 30, perspective: true },
  stones: { target: [80, 6.5, -6], yaw: 0.6, pitch: 0.6, height: 30, perspective: true },
  falls: { target: [84.5, 5, -45], yaw: 0.9, pitch: 0.45, height: 18, perspective: true },
  spring: { target: [4, 7.5, -72], yaw: 0.5, pitch: 0.55, height: 20, perspective: true },
  quarry: { target: [-12, 6.5, -78], yaw: 0.3, pitch: 0.6, height: 26, perspective: true },
  tower: { target: [-52, 14.5, -66], yaw: 0.5, pitch: 0.55, height: 26, perspective: true },
  cave: { target: [-30, 13, -63], yaw: 0.4, pitch: 0.5, height: 16, perspective: true },
  headland: { target: [94, 5, 72], yaw: 0.2, pitch: 0.45, height: 34, perspective: true },
  lighthouse: { target: [91.5, 11, 60.5], yaw: -0.35, pitch: 0.26, height: 24, perspective: true },
  wreck: { target: [-6, 2, 92], yaw: 0.5, pitch: 0.5, height: 16, perspective: true },
  // The lake breach (G2): the dug cell (393,26,168) under the lake's east lip, where the lake takes
  // wb_river_11 and drains into wb_river_08.
  breach: { target: [68.5, 5, -44], yaw: 0.9, pitch: 0.55, height: 22, perspective: true },
};

const MIN_H = 2.2;
const MAX_H = 320;
const ORTHO_DIST = 320;
/** Half-extent of the world the camera may pan over (the 256 m island plus sea). */
const PAN_LIMIT = 135;
/** The lowest that the camera stands over its target. Turned further down, it stays there and raises its eyes to the sky. */
const LOWEST = 0.18;
/** How far it raises them, and by how much its view widens then, in degrees. */
const RAISED = 0.36, WIDER = 18;
const FOV = 32;

export class CameraRig {
  readonly ortho: OrthographicCamera;
  readonly persp: PerspectiveCamera;
  /** Goal state. */
  readonly goal: CameraView;
  /** Smoothed state actually rendered. */
  readonly cur: CameraView;
  follow: { id: string; get(): [number, number, number] | undefined } | undefined;
  cinematic = false;
  maxPitch = 1.35;
  /** Where the target is drawn: how far from the middle, in shares of the width and the height, so that cards beside or below the scene do not hide it. */
  offset = { x: 0, y: 0 };
  panBounds = { minX: -PAN_LIMIT, maxX: PAN_LIMIT, minZ: -PAN_LIMIT, maxZ: PAN_LIMIT };
  #aspect = 16 / 9;
  #blend = 0; // 0 ortho → 1 perspective
  readonly #shift = { x: 0, y: 0 };
  #t = 0;
  /** The pitch from before it looked up. */
  #lookedDown = 0.48;

  constructor() {
    this.ortho = new OrthographicCamera(-1, 1, 1, -1, 1, 900);
    this.persp = new PerspectiveCamera(FOV, 16 / 9, 0.1, 900);
    this.goal = structuredClone(BOOKMARKS.island!);
    this.cur = structuredClone(BOOKMARKS.island!);
    this.#blend = 0;
  }

  get active(): PerspectiveCamera | OrthographicCamera {
    return this.#blend > 0.5 ? this.persp : this.ortho;
  }

  setAspect(aspect: number): void {
    this.#aspect = aspect;
    this.persp.aspect = aspect;
    this.persp.updateProjectionMatrix();
  }

  go(view: CameraView, instant = false): void {
    Object.assign(this.goal, structuredClone(view));
    if (instant) {
      Object.assign(this.cur, structuredClone(view));
      this.#blend = view.perspective ? 1 : 0;
    }
  }

  rotate(dYaw: number): void {
    this.goal.yaw += dYaw;
  }

  orbit(dYaw: number, dPitch: number): void {
    this.goal.yaw += dYaw;
    this.goal.pitch = MathUtils.clamp(this.goal.pitch + dPitch, LOWEST - RAISED, this.maxPitch);
  }

  /**
   * Raises the eyes to the sky, and turns to `azimuth` if it is given: radians from north toward the east.
   * Asked once more, it looks down again.
   */
  lookUp(azimuth?: number): void {
    const { goal } = this;
    if (goal.pitch < LOWEST) {
      goal.pitch = this.#lookedDown;
      return;
    }
    this.#lookedDown = goal.pitch;
    goal.pitch = LOWEST - 0.8 * RAISED;
    goal.height = MathUtils.clamp(goal.height, 8, 60);
    goal.perspective = true;
    if (azimuth !== undefined) goal.yaw += MathUtils.euclideanModulo(-azimuth - goal.yaw + Math.PI, 2 * Math.PI) - Math.PI;
  }

  zoom(factor: number): void {
    this.goal.height = MathUtils.clamp(this.goal.height * factor, MIN_H, MAX_H);
  }

  /** Pan in screen space; dx, dy in fractions of the view height. */
  pan(dx: number, dy: number): void {
    this.follow = undefined;
    const h = this.viewportHeight(this.goal.height);
    const s = Math.sin(this.goal.yaw);
    const c = Math.cos(this.goal.yaw);
    // Screen right = (cos yaw, 0, −sin yaw); screen up on the ground = (−sin yaw, 0, −cos yaw).
    const up = h / Math.max(0.35, Math.sin(this.goal.pitch));
    this.goal.target[0] += (c * dx * h * this.#aspect - s * dy * up) * 1;
    this.goal.target[2] += (-s * dx * h * this.#aspect - c * dy * up) * 1;
    this.goal.target[0] = MathUtils.clamp(this.goal.target[0], this.panBounds.minX, this.panBounds.maxX);
    this.goal.target[2] = MathUtils.clamp(this.goal.target[2], this.panBounds.minZ, this.panBounds.maxZ);
  }

  togglePerspective(): void {
    this.goal.perspective = !this.goal.perspective;
  }

  update(dt: number): void {
    this.#t += dt;
    if (this.follow) {
      const p = this.follow.get();
      if (p) {
        this.goal.target[0] = p[0];
        this.goal.target[1] = p[1] + 0.9;
        this.goal.target[2] = p[2];
      }
    }
    if (this.cinematic) {
      this.goal.yaw += dt * 0.035;
      this.goal.height = MathUtils.clamp(this.goal.height + Math.sin(this.#t * 0.05) * dt * 0.05 * this.goal.height, MIN_H, MAX_H);
    }
    const k = 1 - Math.exp(-dt * 5);
    const kt = 1 - Math.exp(-dt * (this.follow ? 3 : 6));
    for (let i = 0; i < 3; i++) this.cur.target[i] = this.cur.target[i]! + (this.goal.target[i]! - this.cur.target[i]!) * kt;
    this.cur.yaw += (this.goal.yaw - this.cur.yaw) * k;
    this.cur.pitch += (this.goal.pitch - this.cur.pitch) * k;
    // Zoom eases in log space so it feels even at every scale.
    this.cur.height = Math.exp(Math.log(this.cur.height) + (Math.log(this.goal.height) - Math.log(this.cur.height)) * k);
    this.#blend += ((this.goal.perspective ? 1 : 0) - this.#blend) * (1 - Math.exp(-dt * 9));
    this.cur.perspective = this.#blend > 0.5;

    const t = new Vector3(...this.cur.target);
    // The map has no sky.
    const pitch = Math.max(LOWEST, this.cur.pitch), raised = this.cur.perspective ? pitch - this.cur.pitch : 0;
    const fov = FOV + WIDER * MathUtils.smoothstep(raised, 0, RAISED);
    if (fov !== this.persp.fov) {
      this.persp.fov = fov;
      this.persp.updateProjectionMatrix();
    }
    const dir = new Vector3(Math.sin(this.cur.yaw) * Math.cos(pitch), Math.sin(pitch), Math.cos(this.cur.yaw) * Math.cos(pitch));
    // Orthographic.
    const h = this.tall;
    this.ortho.left = (-h * this.#aspect) / 2;
    this.ortho.right = (h * this.#aspect) / 2;
    this.ortho.top = h / 2;
    this.ortho.bottom = -h / 2;
    this.ortho.position.copy(t).addScaledVector(dir, ORTHO_DIST);
    this.ortho.lookAt(t);
    // Perspective framed to show the same height at the target.
    const dist = this.distance;
    this.persp.position.copy(t).addScaledVector(dir, dist);
    this.persp.near = Math.max(0.05, dist * 0.02);
    this.persp.far = dist + 1400;
    this.persp.lookAt(t);
    if (raised > 0) this.persp.rotateX(raised);
    for (const axis of ["x", "y"] as const) this.#shift[axis] += (this.offset[axis] - this.#shift[axis]) * k;
    const { x, y } = this.#shift;
    // Shown through a window on the same view that lies the other way.
    for (const cam of [this.ortho, this.persp]) cam.setViewOffset(this.#aspect, 1, -x * this.#aspect, -y, this.#aspect, 1);
  }

  // A narrow viewer keeps the cottage and its trees in frame when the side panel resizes.
  private viewportHeight(bookmarkSize: number): number {
    return bookmarkSize / Math.min(1, this.#aspect);
  }

  /** World metres visible at the target from the top to the bottom of the picture. */
  get tall(): number {
    return this.viewportHeight(this.cur.height);
  }

  /** Metres from the perspective eye to the target. */
  get distance(): number {
    return this.tall / (2 * Math.tan(MathUtils.degToRad(this.persp.fov / 2)));
  }

  /** Metres per screen pixel at the target (for level-of-detail and voxel density checks). */
  metresPerPixel(viewportHeightPx: number): number {
    return this.tall / viewportHeightPx;
  }
}
