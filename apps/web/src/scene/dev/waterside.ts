import type { Ground } from "../blocks/ground.ts";

// Listen in rings around the camera's focus. Sample densely at the bank and sparsely out to sea.
// Several wet columns together count for more than a puddle or the tip of a narrow stream.
const probes = [{ x: 0, z: 0, radius: 0 }];
for (const radius of [0.75, 1.5, 2.5, 4, 6, 9, 13, 18, 24, 31]) {
  for (let i = 0; i < 16; i++) {
    const angle = (i + radius * 0.1) * Math.PI / 8;
    probes.push({ x: Math.cos(angle) * radius, z: Math.sin(angle) * radius, radius });
  }
}

/** Proximity to open sea and fresh water, each 0–1. All distances are metres. */
export function waterside(ground: Ground | undefined, x: number, z: number, distance: number): { shore: number; water: number } {
  if (!ground?.store.water.length) return { shore: 0, water: 0 };
  const { store } = ground;
  // At island scale the sea can be heard even when the centre of the view is far inland.
  const overview = Math.min(1, Math.max(0, (distance - 100) / 250));
  const sea = overview > 0 && store.water.some(b => b.kind === "sea" && !b.frozen && store.materials[store.materialAt(b.anchor)] === "water") ? 0.18 * overview : 0;
  if (overview === 1) return { shore: sea, water: 0 };
  let surf = 0, fresh = 0;
  for (const p of probes) {
    const bed = ground.exterior(x + p.x, z + p.z)?.block;
    if (!bed) continue;
    const body = ground.waterAtCell({ x: bed.x, y: bed.y + 1, z: bed.z });
    if (!body || body.frozen || store.materials[store.materialAt(body.anchor)] !== "water") continue;
    if (body.kind === "sea") surf += 1 - p.radius / 34;
    else fresh += Math.max(0, 1 - p.radius / 14);
  }
  // A few dozen nearby samples fill the sound. Surf carries farther than a stream.
  return {
    shore: Math.min(1, surf / 45) / (1 + (distance / 104) ** 2) * (1 - overview) + sea,
    water: Math.min(1, fresh / 32) / (1 + (distance / 58) ** 2) * (1 - overview),
  };
}
