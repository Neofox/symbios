import type { CameraView } from "./camera.ts";
import { type BufferGeometry, type Camera, DoubleSide, type Intersection, type Material, type Matrix4, Mesh, MeshBasicMaterial, type OrthographicCamera, Raycaster, Vector3 } from "three";

/** Below this camera height a roof or canopy between the camera and its orbit target is cut away, as when following. */
const CLOSE_HEIGHT = 7.5;

/** What the sightline protects: the followed creature, or the orbit target once the camera is close. */
export function sightlineFocus(view: CameraView, followed: Vector3 | undefined, out: Vector3): Vector3 | undefined {
  if (followed) return followed;
  if (view.height >= CLOSE_HEIGHT) return undefined;
  return out.set(view.target[0], view.target[1], view.target[2]);
}

/** The ray starts at the follow target's chest and ends at the camera's near plane. */
export class FollowSightline {
  readonly target = new Vector3();
  readonly #caster = new Raycaster();
  readonly #mesh = new Mesh(undefined, new MeshBasicMaterial({ side: DoubleSide }));
  readonly #hits: Intersection[] = [];
  readonly #eye = new Vector3();
  readonly #forward = new Vector3();
  readonly #direction = new Vector3();
  revision = 0;

  update(camera: Camera, feet: Vector3 | undefined): this | undefined {
    if (!feet) return undefined;
    this.target.copy(feet);
    this.target.y += 0.9;
    camera.getWorldPosition(this.#eye).sub(this.target);
    camera.getWorldDirection(this.#forward).negate();
    const depth = this.#eye.dot(this.#forward);
    const near = (camera as OrthographicCamera).near;
    if (depth <= near) return undefined;
    const ortho = (camera as OrthographicCamera).isOrthographicCamera;
    this.#direction.copy(ortho ? this.#forward : this.#eye).normalize();
    const far = (depth - near) / this.#direction.dot(this.#forward);
    const { ray } = this.#caster;
    if (!ray.origin.equals(this.target) || !ray.direction.equals(this.#direction) || this.#caster.far !== far) {
      this.#caster.set(this.target, this.#direction);
      this.#caster.far = far;
      this.revision++;
    }
    return this;
  }

  /** Tests only authored surfaces within the finite sightline, including when the camera is inside foliage. */
  hits(geometry: BufferGeometry, world: Matrix4): boolean {
    if (!geometry.boundingBox) geometry.computeBoundingBox();
    this.#mesh.geometry = geometry;
    this.#mesh.matrixWorld.copy(world);
    this.#hits.length = 0;
    this.#mesh.raycast(this.#caster, this.#hits);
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
 * Screen-door threshold of a fragment, in (0, 1): a 4 × 4 ordered dither anchored in drawing-buffer pixels,
 * so it holds still while the camera does. Guarded, since a cut canopy includes it twice (sight-bubble.ts).
 */
export const DITHER_GLSL = `#ifndef DITHER_THRESHOLD
#define DITHER_THRESHOLD
float ditherThreshold() {
  ivec2 p = ivec2(gl_FragCoord.xy) & ivec2(3);
  int lo = ((p.x ^ p.y) & 1) * 2 + (p.y & 1);
  int hi = (((p.x ^ p.y) >> 1) & 1) * 2 + ((p.y >> 1) & 1);
  return (float(lo * 4 + hi) + 0.5) / 16.0;
}
#endif`;

/** Opaque screen-door coverage. Matching discard positions on every leaf layer leave the creature visible. */
export function canopyMaterial(base: Material, instanced: boolean): Material {
  const material = base.clone();
  material.customProgramCacheKey = () => base.customProgramCacheKey() + (instanced ? "_canopy_instance" : "_canopy");
  material.onBeforeCompile = (shader, renderer) => {
    base.onBeforeCompile(shader, renderer);
    shader.fragmentShader = shader.fragmentShader.replace("#include <common>", `#include <common>\n${DITHER_GLSL}`);
    if (instanced) {
      shader.vertexShader = shader.vertexShader
        .replace("#include <common>", "#include <common>\nattribute float canopyCoverage;\nvarying float vCanopyCoverage;")
        .replace("#include <begin_vertex>", "#include <begin_vertex>\nvCanopyCoverage = canopyCoverage;");
      shader.fragmentShader = shader.fragmentShader.replace("#include <common>", "#include <common>\nvarying float vCanopyCoverage;");
    }
    const coverage = instanced ? "vCanopyCoverage" : "opacity";
    shader.fragmentShader = shader.fragmentShader.replace("#include <alphatest_fragment>", `#include <alphatest_fragment>
      if (ditherThreshold() >= ${coverage}) discard;`);
  };
  return material;
}

export const OCCLUDING_COVERAGE = 0.125;

export function approachCoverage(current: number, obscuring: boolean, dt: number): number {
  const step = Math.max(0, dt) * 4;
  return obscuring ? Math.max(OCCLUDING_COVERAGE, current - step) : Math.min(1, current + step);
}
