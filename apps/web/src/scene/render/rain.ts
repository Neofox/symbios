import { BufferAttribute, BufferGeometry, DynamicDrawUsage, LineBasicMaterial, LineSegments } from "three";
import type { Environment } from "@symbios/contracts";
import type { Ground } from "../blocks/ground.ts";
import type { CameraView } from "./camera.ts";

const CAPACITY = 1200;
const WIDTH = 26;
const HEIGHT = 10;
const wrap = (x: number, span: number) => x - Math.floor(x / span) * span;

/** World-space streaks around the observer. Draw only inside the sampled Go weather region (ADR 0013).
 * Density follows measured rainfall. Motion uses visual seconds like falls. */
export function createRain() {
  const geometry = new BufferGeometry();
  const positions = new Float32Array(CAPACITY * 6);
  const attribute = new BufferAttribute(positions, 3).setUsage(DynamicDrawUsage);
  geometry.setAttribute("position", attribute);
  geometry.setDrawRange(0, 0);
  const material = new LineBasicMaterial({ color: 0xd4eaff, transparent: true, opacity: 0.5, depthWrite: false });
  const lines = new LineSegments(geometry, material);
  lines.frustumCulled = false;
  lines.name = "regional rain";

  function update(seconds: number, view: CameraView, env: Environment | undefined, ground: Ground | undefined): void {
    const rate = env?.region && env.variables.find((v) => v.variable === "precipitation_rate" && v.freshness === "fresh")?.value;
    geometry.setDrawRange(0, 0);
    lines.visible = false;
    if (!ground || !rate || rate <= 0 || view.height >= 45) return;
    const { origin, size, blockMeters: bm } = ground.store.volume;
    const east = origin.x + Math.floor(size.x / 2) * bm;
    const south = origin.z + Math.floor(size.z / 2) * bm;
    const isEast = env.region!.endsWith("east");
    const isSouth = env.region!.startsWith("south");
    const left = view.target[0] - WIDTH / 2;
    const back = view.target[2] - WIDTH / 2;
    // Wrap a fixed pattern around the focus, keeping drops stationary in x/z when panning.
    const count = Math.min(CAPACITY, Math.ceil(185 * Math.sqrt(rate)));
    let offset = 0;
    for (let i = 1; i <= count; i++) {
      const x = left + wrap(i * 17.1323 - left, WIDTH);
      const z = back + wrap(i * 9.3137 - back, WIDTH);
      if ((x >= east) !== isEast || (z >= south) !== isSouth) continue;
      const surface = ground.exterior(x, z)?.topY;
      if (surface === undefined) continue;
      const y = surface + wrap(i * 3.8417 - seconds * 8, HEIGHT);
      positions[offset++] = x;
      positions[offset++] = y;
      positions[offset++] = z;
      positions[offset++] = x;
      positions[offset++] = y + 0.17;
      positions[offset++] = z;
    }
    lines.visible = offset > 0;
    material.opacity = (0.25 + 0.32 * env.daylight) * Math.min(1, (45 - view.height) / 20);
    geometry.setDrawRange(0, offset / 3);
    attribute.needsUpdate = true;
  }

  return { lines, update, dispose() { geometry.dispose(); material.dispose(); } };
}
