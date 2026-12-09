import { Frustum, Matrix4, Plane, Vector3, type Camera } from "three";
import type { Ground } from "../blocks/ground.ts";

/**
 * The sun's shadow box, fitted to what the camera sees.
 *
 * One orthographic shadow map must cover every visible receiver. A box that
 * only followed the camera target left distant ground unshadowed, and its edge
 * showed as a straight line sweeping over the island as the camera moved.
 *
 * The fit:
 * 1. screen rays are marched over the terrain to learn how deep the view
 *    reaches and the height range of the ground it meets;
 * 2. the receivers lie in the camera frustum cut at that depth, inside the
 *    island and within that height range (plus tall objects): a convex volume
 *    whose corners are found exactly, whatever lies between the rays;
 * 3. the box is that volume's bounds in light space, snapped to whole shadow
 *    texels and to quarter-octave sizes so panning and orbiting do not make
 *    shadow edges crawl.
 *
 * Pure apart from refreshing the camera's world matrix.
 */

export interface SunShadowFrame {
  /** Point the light looks at (centre of the box). */
  target: [number, number, number];
  /** Light position: on the sun side of the target, far enough for distant casters. */
  position: [number, number, number];
  /** Half the side of the square box, in metres. */
  half: number;
  near: number;
  far: number;
}

/** The terrain as the shadow fit sees it. */
export interface ShadowGround {
  minX: number;
  minZ: number;
  maxX: number;
  maxZ: number;
  /** Highest ground anywhere, in metres. */
  top: number;
  height(x: number, z: number): number;
}

/**
 * The block world for the fit: the exterior top of every block column (Ground.exterior), the
 * highest exposed solid, which is a receiver's upper bound (a column maximum suits the sun's box
 * even under a bridge, though never a creature's feet). The volume's footprint bounds the island.
 * Heights are read lazily from Ground's per-chunk-column cache; `top` scans only the highest
 * chunk layers that hold a solid block.
 */
export function blockShadowGround(ground: Ground): ShadowGround {
  const store = ground.store;
  const v = store.volume;
  const bm = v.blockMeters;
  const w = v.size.x;
  const dep = v.size.z;
  const ox = v.origin.x;
  const oz = v.origin.z;
  // A column's height is the top of its exterior block, or the volume's floor without one.
  const topOf = (by: number): number => (by < 0 ? v.origin.y : v.origin.y + (by + 1) * bm);
  // The highest top: a column without a solid block tops out at the floor, below every block top.
  const top = topOf(ground.highestSolid());
  const inv = 1 / bm;
  return {
    minX: ox,
    minZ: oz,
    maxX: ox + w * bm,
    maxZ: oz + dep * bm,
    top,
    height(x, z) {
      const cx = Math.min(w - 1, Math.max(0, Math.floor((x - ox) * inv)));
      const cz = Math.min(dep - 1, Math.max(0, Math.floor((z - oz) * inv)));
      return topOf(ground.exteriorColumns(cx >> 4, cz >> 4)[(cx & 15) + 16 * (cz & 15)]!);
    },
  };
}

/** Objects up to this height above the ground (trees, ruins) count as receivers. */
const TALL = 12;
/** Screen rays per side, minus one. */
const RAYS = 10;
/** Extra rays along each screen edge, where the view reaches furthest. */
const BORDER_RAYS = 24;
/** Depth past the deepest ground hit still treated as visible (what falls between the rays). */
const DEPTH_SLACK = 1.5;
/** The same when some rays meet no ground (sky or sea past the island's edge): grazing views reach farther between rays. */
const OPEN_DEPTH_SLACK = 2;
/** Metres added around the volume. */
const MARGIN = 1;
const MIN_HALF = 6;
const MAX_HALF = 200;
/** Box sizes per doubling: MIN_HALF × 2^(k / 4). */
const SIZE_STEPS = 4;
/** Metres toward the sun past the nearest receiver that still cast into the box. */
const CASTER_REACH = 160;

const a = new Vector3();
const d = new Vector3();
const p = new Vector3();
const X = new Vector3();
const Y = new Vector3();
const Z = new Vector3();
const eye = new Vector3();
const fwd = new Vector3();
const m4 = new Matrix4();
const frustum = new Frustum();
/** The far cut, the island's four sides and the height range; reused across fits. */
const bounds = Array.from({ length: 7 }, () => new Plane());
const planes: Plane[] = [];
const c = new Vector3();
const jk = new Vector3();
const ki = new Vector3();
const ij = new Vector3();

export function fitSunShadow(camera: Camera, keyDir: readonly [number, number, number], ground: ShadowGround, mapSize: number): SunShadowFrame {
  camera.updateMatrixWorld();
  camera.getWorldPosition(eye);
  camera.getWorldDirection(fwd);

  // 1. How deep the view reaches, and the height range of the ground it meets.
  let depth = 0;
  let low = Infinity;
  let high = -Infinity;
  let open = false;
  const hit = (q: Vector3) => {
    depth = Math.max(depth, (q.x - eye.x) * fwd.x + (q.y - eye.y) * fwd.y + (q.z - eye.z) * fwd.z);
    low = Math.min(low, q.y);
    high = Math.max(high, q.y);
  };
  const ray = (nx: number, ny: number) => {
    a.set(nx, ny, -1).unproject(camera);
    d.set(nx, ny, 1).unproject(camera).sub(a);
    const span = clipRay(a, d, ground);
    if (!span) {
      open = true;
      return;
    }
    d.normalize();
    if (!march(span[0], span[1], ground, hit)) open = true;
  };
  for (let j = 0; j <= RAYS; j++) for (let i = 0; i <= RAYS; i++) ray(-1 + (2 * i) / RAYS, -1 + (2 * j) / RAYS);
  for (let k = 0; k < BORDER_RAYS; k++) {
    const u = -1 + (2 * (k + 0.5)) / BORDER_RAYS;
    ray(u, -1);
    ray(u, 1);
    ray(-1, u);
    ray(1, u);
  }

  // Light-space axes as Object3D.lookAt builds them for the shadow camera (up = +Y).
  Z.set(keyDir[0], keyDir[1], keyDir[2]).normalize();
  X.set(0, 1, 0).cross(Z);
  if (X.lengthSq() < 1e-8) X.set(1, 0, 0);
  X.normalize();
  Y.copy(Z).cross(X);

  let minX = Infinity;
  let maxX = -Infinity;
  let minY = Infinity;
  let maxY = -Infinity;
  let minZ = Infinity;
  let maxZ = -Infinity;
  const add = (q: Vector3) => {
    const x = q.dot(X);
    const y = q.dot(Y);
    const z = q.dot(Z);
    minX = Math.min(minX, x);
    maxX = Math.max(maxX, x);
    minY = Math.min(minY, y);
    maxY = Math.max(maxY, y);
    minZ = Math.min(minZ, z);
    maxZ = Math.max(maxZ, z);
  };

  if (low !== Infinity) {
    // 2. Corners of: frustum (far side at the slackened depth) ∩ island ∩ height range.
    m4.multiplyMatrices(camera.projectionMatrix, camera.matrixWorldInverse);
    frustum.setFromProjectionMatrix(m4);
    planes.length = 0;
    // The frustum's own far plane is replaced by the cut at the depth the view reaches.
    for (const pl of frustum.planes) if (pl.normal.dot(fwd) > -0.99) planes.push(pl);
    const [far, west, east, south, north, floor, ceiling] = bounds as [Plane, Plane, Plane, Plane, Plane, Plane, Plane];
    far.normal.copy(fwd).negate();
    far.constant = fwd.dot(eye) + depth * (open ? OPEN_DEPTH_SLACK : DEPTH_SLACK) + MARGIN;
    west.set(p.set(1, 0, 0), -ground.minX);
    east.set(p.set(-1, 0, 0), ground.maxX);
    south.set(p.set(0, 0, 1), -ground.minZ);
    north.set(p.set(0, 0, -1), ground.maxZ);
    floor.set(p.set(0, 1, 0), -(low - MARGIN));
    ceiling.set(p.set(0, -1, 0), high + TALL);
    planes.push(...bounds);
    corners(planes, add);
  }
  if (minX === Infinity) {
    // Nothing of the island in view: a small box under the camera.
    add(p.set(eye.x, 0, eye.z));
  }

  let half = Math.max(maxX - minX, maxY - minY) / 2 + MARGIN;
  half = MIN_HALF * 2 ** (Math.ceil(Math.log2(Math.max(1, half / MIN_HALF)) * SIZE_STEPS) / SIZE_STEPS);
  half = Math.min(MAX_HALF, half);
  const texel = (2 * half) / mapSize;
  const cx = Math.round((minX + maxX) / 2 / texel) * texel;
  const cy = Math.round((minY + maxY) / 2 / texel) * texel;
  const cz = (minZ + maxZ) / 2;
  // Depth from the light of a point q is (cz + dist) − q·Z: 1 for a caster
  // CASTER_REACH beyond the receiver nearest the sun, and just past the farthest.
  const dist = 1 + maxZ + CASTER_REACH - cz;
  const target = X.clone().multiplyScalar(cx).addScaledVector(Y, cy).addScaledVector(Z, cz);
  const position = target.clone().addScaledVector(Z, dist);
  return {
    target: [target.x, target.y, target.z],
    position: [position.x, position.y, position.z],
    half,
    near: 1,
    far: cz + dist - minZ + MARGIN,
  };
}

/** Vertices of the convex volume where every plane's distance is ≥ 0: each triple of planes meeting inside all the others. */
function corners(planes: Plane[], add: (q: Vector3) => void): void {
  for (let i = 0; i < planes.length; i++)
    for (let j = i + 1; j < planes.length; j++)
      for (let k = j + 1; k < planes.length; k++) {
        const pi = planes[i]!;
        const pj = planes[j]!;
        const pk = planes[k]!;
        jk.crossVectors(pj.normal, pk.normal);
        const det = pi.normal.dot(jk);
        if (Math.abs(det) < 1e-9) continue;
        ki.crossVectors(pk.normal, pi.normal);
        ij.crossVectors(pi.normal, pj.normal);
        c.copy(jk).multiplyScalar(-pi.constant).addScaledVector(ki, -pj.constant).addScaledVector(ij, -pk.constant).divideScalar(det);
        if (insideAll(planes, c)) add(c);
      }
}

function insideAll(planes: Plane[], q: Vector3): boolean {
  for (const pl of planes) if (pl.distanceToPoint(q) < -1e-4) return false;
  return true;
}

/** The part of the ray a + s·d (d not normalised; s in metres along it) inside the island box and below the tallest receiver. */
function clipRay(o: Vector3, dir: Vector3, g: ShadowGround): [number, number] | undefined {
  const len = dir.length();
  let s0 = 0;
  let s1 = len;
  const slab = (origin: number, delta: number, lo: number, hi: number) => {
    const v = delta / len;
    if (Math.abs(v) < 1e-9) {
      if (origin < lo || origin > hi) s1 = -1;
      return;
    }
    let t0 = (lo - origin) / v;
    let t1 = (hi - origin) / v;
    if (t0 > t1) [t0, t1] = [t1, t0];
    s0 = Math.max(s0, t0);
    s1 = Math.min(s1, t1);
  };
  slab(o.x, dir.x, g.minX, g.maxX);
  slab(o.z, dir.z, g.minZ, g.maxZ);
  slab(o.y, dir.y, -Infinity, g.top + TALL);
  return s0 < s1 ? [s0, s1] : undefined;
}

/** Walks the normalised ray (a, d) from s0 to s1 and reports where it meets the ground; false if it never does. */
function march(s0: number, s1: number, g: ShadowGround, hit: (q: Vector3) => void): boolean {
  const ax = a.x;
  const ay = a.y;
  const az = a.z;
  const dx = d.x;
  const dy = d.y;
  const dz = d.z;
  const clearance = (s: number) => ay + dy * s - g.height(ax + dx * s, az + dz * s);
  const step = (s: number) => Math.min(4, Math.max(0.5, s * 0.02));
  if (clearance(s0) <= 0) {
    // A camera inside a hill sees out through it (its faces point away): start where the ray leaves the ground.
    if (s0 > 0) return true; // entering the island box from the side under its ground: hidden by the sea floor
    while (s0 < s1 && clearance(s0) <= 0) s0 += step(s0);
    if (s0 >= s1) return true;
  }
  let prev = s0;
  for (let s = s0; s < s1; ) {
    s = Math.min(s1, s + step(s));
    if (clearance(s) <= 0) {
      let lo = prev;
      let hi = s;
      for (let k = 0; k < 8; k++) {
        const mid = (lo + hi) / 2;
        if (clearance(mid) > 0) lo = mid;
        else hi = mid;
      }
      hit(p.set(ax + dx * hi, ay + dy * hi, az + dz * hi));
      return true;
    }
    prev = s;
  }
  return false;
}
