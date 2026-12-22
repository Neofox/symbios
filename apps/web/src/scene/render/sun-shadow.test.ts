import { DirectionalLight, Vector3 } from "three";
import { describe, expect, it } from "vitest";
import { islandBlocks } from "../fixtures/island-export.ts";
import { BOOKMARKS, CameraRig, type CameraView } from "./camera.ts";
import { lightingFor } from "./daylight.ts";
import { ShadowRefresh } from "./shadow-refresh.ts";
import { blockShadowGround, fitSunShadow, type SunShadowFrame } from "./sun-shadow.ts";

// The committed island export. The fit uses Ground's exterior tops; the checks below use the
// exposed block geometry, scanned straight from the verified store: a column's highest solid block.
const { store, rules, ground: islandGround0 } = islandBlocks();
const v = store.volume;
const solid = new Set(rules.materials.flatMap((m, i) => (m.category === "ground" || m.category === "building" || m.category === "bedrock" ? [i] : [])));
const columnTop = new Float32Array(v.size.x * v.size.z).fill(Number.NaN);
const ground = (x: number, z: number): number | undefined => {
  const bx = Math.floor((x - v.origin.x) / v.blockMeters);
  const bz = Math.floor((z - v.origin.z) / v.blockMeters);
  if (bx < 0 || bz < 0 || bx >= v.size.x || bz >= v.size.z) return undefined;
  const k = bz * v.size.x + bx;
  if (Number.isNaN(columnTop[k]!)) {
    let y = v.size.y - 1;
    while (y >= 0 && !solid.has(store.materialAt({ x: bx, y, z: bz }))) y--;
    columnTop[k] = v.origin.y + (y + 1) * v.blockMeters;
  }
  return columnTop[k]!;
};
const islandGround = blockShadowGround(islandGround0);
const MAP = 4096;
/** Height above the ground that the coverage check treats as a visible receiver (trees, ruins). */
const TALL = 10;

function camera(view: CameraView, aspect = 16 / 9) {
  const rig = new CameraRig();
  rig.setAspect(aspect);
  rig.go(view, true);
  rig.update(0);
  rig.active.updateMatrixWorld(true);
  return rig.active;
}

function axes(keyDir: readonly [number, number, number]) {
  const z = new Vector3(...keyDir).normalize();
  const x = new Vector3(0, 1, 0).cross(z).normalize();
  return { x, y: z.clone().cross(x), z };
}

/** Visible receivers along a 17 × 17 grid of screen rays: the ground hit, and where each ray first comes within TALL of the ground. */
function receivers(cam: ReturnType<typeof camera>): Vector3[] {
  const out: Vector3[] = [];
  const N = 16;
  for (let j = 0; j <= N; j++)
    for (let i = 0; i <= N; i++) {
      const a = new Vector3(-1 + (2 * i) / N, -1 + (2 * j) / N, -1).unproject(cam);
      const d = new Vector3(-1 + (2 * i) / N, -1 + (2 * j) / N, 1).unproject(cam).sub(a).normalize();
      let tall = false;
      let outside = false;
      // A camera inside a hill sees out through it: skip until the ray leaves the ground.
      let buried = true;
      for (let s = 0; s < 1000; s += 0.25) {
        const p = a.clone().addScaledVector(d, s);
        const g = ground(p.x, p.z);
        if (g === undefined) {
          outside = true;
          buried = false;
          continue;
        }
        // Entering the island from the side under its ground: hidden behind the sea floor.
        if (outside && p.y <= g) break;
        outside = false;
        if (buried && p.y <= g) continue;
        buried = false;
        if (!tall && p.y <= g + TALL) {
          out.push(p);
          tall = true;
        }
        if (p.y <= g) {
          out.push(p);
          break;
        }
      }
    }
  return out;
}

function inside(f: SunShadowFrame, keyDir: readonly [number, number, number], p: Vector3) {
  const { x, y, z } = axes(keyDir);
  const rel = p.clone().sub(new Vector3(...f.target));
  const depth = new Vector3(...f.position).sub(p).dot(z);
  return Math.abs(rel.dot(x)) <= f.half && Math.abs(rel.dot(y)) <= f.half && depth >= f.near && depth <= f.far;
}

const SUNS = [0.5, 0.3, 0.72];

// Thousands of rays over the whole island: seconds of work each, more on a busy machine.
describe("sun shadow box", { timeout: 60_000 }, () => {
  it("covers every visible receiver for every bookmark, at noon and with a low sun", () => {
    for (const tod of SUNS) {
      const { keyDir } = lightingFor(tod, 1);
      for (const [name, view] of Object.entries(BOOKMARKS)) {
        const cam = camera(view);
        const f = fitSunShadow(cam, keyDir, islandGround, MAP);
        const missed = receivers(cam).filter((p) => !inside(f, keyDir, p));
        expect(missed.length, `${name} at ${tod}: ${missed.length} receivers outside the box`).toBe(0);
      }
    }
  });

  it("puts every visible receiver inside three's own shadow camera", () => {
    // Pins the light-space convention against DirectionalLightShadow itself, not the test's copy of it.
    for (const tod of SUNS) {
      const { keyDir } = lightingFor(tod, 1);
      for (const [name, view] of Object.entries(BOOKMARKS)) {
        const cam = camera(view);
        const f = fitSunShadow(cam, keyDir, islandGround, MAP);
        // The light shines from the sun's side: the same position also lights the scene.
        const toSun = new Vector3(...f.position).sub(new Vector3(...f.target)).normalize();
        expect(toSun.dot(new Vector3(...keyDir).normalize()), `${name} at ${tod}`).toBeGreaterThan(0.9999);
        const light = new DirectionalLight();
        light.position.set(...f.position);
        light.target.position.set(...f.target);
        light.updateMatrixWorld();
        light.target.updateMatrixWorld();
        Object.assign(light.shadow.camera, { left: -f.half, right: f.half, top: f.half, bottom: -f.half, near: f.near, far: f.far });
        light.shadow.camera.updateProjectionMatrix();
        light.shadow.updateMatrices(light);
        const outside = receivers(cam).filter((p) => {
          const q = p.clone().project(light.shadow.camera);
          return Math.max(Math.abs(q.x), Math.abs(q.y), Math.abs(q.z)) > 1 + 1e-6;
        });
        expect(outside.length, `${name} at ${tod}`).toBe(0);
      }
    }
  });

  it("covers every visible receiver for free camera views anywhere on the island", () => {
    let seed = 7;
    const rnd = () => ((seed = (seed * 1103515245 + 12345) % 2147483648) / 2147483648);
    for (let k = 0; k < 40; k++) {
      const view: CameraView = {
        target: [-120 + rnd() * 240, rnd() * 12, -120 + rnd() * 240],
        yaw: rnd() * Math.PI * 2,
        pitch: 0.18 + rnd() * (1.35 - 0.18),
        height: 2.2 * Math.exp(rnd() * Math.log(320 / 2.2)),
        perspective: rnd() < 0.85,
      };
      const aspect = k % 2 ? 16 / 9 : 1.2;
      const { keyDir } = lightingFor(k % 3 ? 0.72 : 0.42, 1);
      const cam = camera(view, aspect);
      const f = fitSunShadow(cam, keyDir, islandGround, MAP);
      const missed = receivers(cam).filter((p) => !inside(f, keyDir, p));
      expect(missed.length, `view ${k} ${JSON.stringify(view)}: ${missed.length} receivers outside the box`).toBe(0);
    }
  });

  it("covers every visible receiver for views from the coast, including ones looking out to sea", () => {
    const missed: string[] = [];
    for (const target of [[134, 0, 0], [-134, 0, 20], [0, 0, 134], [30, 0, -134]] as [number, number, number][])
      for (let k = 0; k < 8; k++)
        for (const [pitch, height] of [[0.18, 2.2], [0.18, 12], [0.5, 60]] as const) {
          const view: CameraView = { target, yaw: (k * Math.PI) / 4, pitch, height, perspective: true };
          const { keyDir } = lightingFor(k % 2 ? 0.72 : 0.3, 1);
          const cam = camera(view);
          const f = fitSunShadow(cam, keyDir, islandGround, MAP);
          const n = receivers(cam).filter((p) => !inside(f, keyDir, p)).length;
          if (n) missed.push(`${JSON.stringify(view)}: ${n}`);
        }
    expect(missed, missed.join("\n")).toEqual([]);
  });

  it("still covers the view after camera moves too small to refresh the shadow map", () => {
    // The box is refitted only when ShadowRefresh redraws the map; in between, the camera may drift by its tolerances.
    for (const tod of SUNS) {
      const { keyDir } = lightingFor(tod, 1);
      for (const [name, view] of Object.entries(BOOKMARKS)) {
        const f = fitSunShadow(camera(view), keyDir, islandGround, MAP);
        const refresh = new ShadowRefresh();
        refresh.shouldRefresh(0, view, keyDir, false);
        const pan = Math.max(1 / 64, view.height * 0.001) * 0.99;
        for (const [dYaw, dPitch, dHeight, dx, dz] of [
          [0.0039, 0, 0, 0, 0],
          [-0.0039, 0, 0, 0, 0],
          [0, 0.0039, 0, 0, 0],
          [0, -0.0039, 0, 0, 0],
          [0, 0, 0.0019, 0, 0],
          [0, 0, -0.0019, 0, 0],
          [0.0039, -0.0039, 0.0019, pan, pan],
          [-0.0039, -0.0039, 0.0019, -pan, pan],
          [0.0039, 0.0039, -0.0019, pan, -pan],
          [-0.0039, 0.0039, 0.0019, -pan, -pan],
        ] as const) {
          const moved: CameraView = {
            ...view,
            yaw: view.yaw + dYaw,
            pitch: view.pitch + dPitch,
            height: view.height * (1 + dHeight),
            target: [view.target[0] + dx, view.target[1], view.target[2] + dz],
          };
          expect(refresh.shouldRefresh(16, moved, keyDir, false), `${name}: a move this small must not refresh`).toBe(false);
          const missed = receivers(camera(moved)).filter((p) => !inside(f, keyDir, p));
          expect(missed.length, `${name} at ${tod} moved by ${[dYaw, dPitch, dHeight, dx, dz]}: ${missed.length} receivers outside the stale box`).toBe(0);
        }
      }
    }
  });

  it("keeps close-ups within twice the old fixed 18 m box", () => {
    for (const tod of SUNS)
      for (const name of ["creature", "bank", "garden"]) {
        const f = fitSunShadow(camera(BOOKMARKS[name]!), lightingFor(tod, 1).keyDir, islandGround, MAP);
        expect(f.half, `${name} at ${tod}`).toBeLessThanOrEqual(18 * 2);
      }
  });

  it("snaps the box to whole shadow texels and a few fixed sizes, so moving the camera does not crawl", () => {
    const { keyDir } = lightingFor(0.72, 1);
    const { x, y } = axes(keyDir);
    const sizes = new Set<number>();
    for (let k = 0; k < 40; k++) {
      const view = { ...BOOKMARKS.headland!, target: [100 + k * 0.37, 3, 72 - k * 0.21] as [number, number, number], height: 20 + k };
      const f = fitSunShadow(camera(view), keyDir, islandGround, MAP);
      const texel = (2 * f.half) / MAP;
      const target = new Vector3(...f.target);
      for (const axis of [x, y]) {
        const n = target.dot(axis) / texel;
        expect(Math.abs(n - Math.round(n))).toBeLessThan(1e-3);
      }
      sizes.add(f.half);
    }
    expect(sizes.size).toBeLessThanOrEqual(10);
  });

  it("reaches casters far toward a low sun", () => {
    const { keyDir } = lightingFor(0.72, 1);
    const cam = camera(BOOKMARKS.headland!);
    const f = fitSunShadow(cam, keyDir, islandGround, MAP);
    const z = axes(keyDir).z;
    const nearest = Math.min(...receivers(cam).map((p) => new Vector3(...f.position).sub(p).dot(z)));
    expect(nearest - f.near).toBeGreaterThanOrEqual(120);
  });
});
