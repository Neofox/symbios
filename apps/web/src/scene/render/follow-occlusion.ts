import type { CameraView } from "./camera.ts";
import { type BufferGeometry, type Camera, DoubleSide, type Intersection, type Material, type Matrix4, Mesh, MeshBasicMaterial, type OrthographicCamera, Raycaster, Vector3 } from "three";

/** Below this camera height a canopy between the camera and its orbit target fades, as when following. */
const CLOSE_HEIGHT = 7.5;

/** What the sightline protects: the followed creature, or the orbit target once the camera is close. */
export function sightlineFocus(view: CameraView, followed: Vector3 | undefined, out: Vector3): Vector3 | undefined {
  if (followed) return followed;
  if (view.height >= CLOSE_HEIGHT) return undefined;
  return out.set(view.target[0], view.target[1], view.target[2]);
}

/** The ray starts at the follow target's chest and ends at the camera's near plane. More may start at other places, such as those of an open room. */
export class FollowSightline {
  readonly target = new Vector3();
  readonly #casters = [new Raycaster()];
  #rays = 0;
  readonly #mesh = new Mesh(undefined, new MeshBasicMaterial({ side: DoubleSide }));
  readonly #hits: Intersection[] = [];
  readonly #eye = new Vector3();
  readonly #forward = new Vector3();
  readonly #direction = new Vector3();
  revision = 0;

  update(camera: Camera, feet: Vector3 | undefined, more: readonly Vector3[] = []): this | undefined {
    if (!feet) return undefined;
    this.target.copy(feet);
    this.target.y += 0.9;
    camera.getWorldDirection(this.#forward).negate();
    let rays = 0;
    for (const from of [this.target, ...more]) if (this.#aim(rays, camera, from)) rays++;
    if (rays !== this.#rays) this.revision++;
    this.#rays = rays;
    return rays ? this : undefined;
  }

  #aim(ray: number, camera: Camera, from: Vector3): boolean {
    camera.getWorldPosition(this.#eye).sub(from);
    const depth = this.#eye.dot(this.#forward);
    const near = (camera as OrthographicCamera).near;
    if (depth <= near) return false;
    const ortho = (camera as OrthographicCamera).isOrthographicCamera;
    this.#direction.copy(ortho ? this.#forward : this.#eye).normalize();
    const far = (depth - near) / this.#direction.dot(this.#forward);
    const caster = (this.#casters[ray] ??= new Raycaster());
    if (!caster.ray.origin.equals(from) || !caster.ray.direction.equals(this.#direction) || caster.far !== far) {
      caster.set(from, this.#direction);
      caster.far = far;
      this.revision++;
    }
    return true;
  }

  /** Tests only authored surfaces within the finite sightlines, including when the camera is inside foliage. */
  hits(geometry: BufferGeometry, world: Matrix4): boolean {
    if (!geometry.boundingBox) geometry.computeBoundingBox();
    this.#mesh.geometry = geometry;
    this.#mesh.matrixWorld.copy(world);
    this.#hits.length = 0;
    for (let ray = 0; ray < this.#rays && !this.#hits.length; ray++) this.#mesh.raycast(this.#casters[ray]!, this.#hits);
    return this.#hits.length > 0;
  }
}

/** Quantized GLBs put each part's render geometry in a named child (at every baked LOD). */
export function isCanopy(name: string): boolean {
  return /^(?:canopy|needles)(?:__lod\d+)?__geo$/.test(name);
}

/** Orchard fruit uses the crown's coverage and must never obstruct the ray independently. */
export function isCrownDetail(name: string): boolean {
  return /^fruit_(?:full|partial)(?:__lod\d+)?__geo$/.test(name);
}

/**
 * Leaves the share `coverage` of the pixels, a GLSL expression: a 4x4 ordered dither, anchored in drawing-buffer
 * pixels. Whatever lets as much through does so at the same pixels, so one thing never fills the holes of another.
 */
export const screenDoor = (coverage: string): string => /* glsl */ `
      if (${coverage} < 1.0) {
        ivec2 p = ivec2(gl_FragCoord.xy) & ivec2(3);
        int lo = ((p.x ^ p.y) & 1) * 2 + (p.y & 1);
        int hi = (((p.x ^ p.y) >> 1) & 1) * 2 + ((p.y >> 1) & 1);
        if ((float(lo * 4 + hi) + 0.5) / 16.0 >= ${coverage}) discard;
      }`;

/** Opaque screen-door coverage. Matching discard positions on every leaf layer leave the creature visible. */
export function canopyMaterial(base: Material, instanced: boolean): Material {
  const material = base.clone();
  material.customProgramCacheKey = () => base.customProgramCacheKey() + (instanced ? "_canopy_instance" : "_canopy");
  material.onBeforeCompile = (shader, renderer) => {
    base.onBeforeCompile(shader, renderer);
    if (instanced) {
      shader.vertexShader = shader.vertexShader
        .replace("#include <common>", "#include <common>\nattribute float canopyCoverage;\nvarying float vCanopyCoverage;")
        .replace("#include <begin_vertex>", "#include <begin_vertex>\nvCanopyCoverage = canopyCoverage;");
      shader.fragmentShader = shader.fragmentShader.replace("#include <common>", "#include <common>\nvarying float vCanopyCoverage;");
    }
    const coverage = instanced ? "vCanopyCoverage" : "opacity";
    shader.fragmentShader = shader.fragmentShader.replace("#include <alphatest_fragment>", `#include <alphatest_fragment>\n${screenDoor(coverage)}`);
  };
  return material;
}

export const OCCLUDING_COVERAGE = 0.125;

export function approachCoverage(current: number, obscuring: boolean, dt: number): number {
  const step = Math.max(0, dt) * 4;
  return obscuring ? Math.max(OCCLUDING_COVERAGE, current - step) : Math.min(1, current + step);
}
