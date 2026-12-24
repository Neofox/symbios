// A gramophone: a box with a crank, a record on it, and a horn that is larger than the box.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.gramophone",
  version: 1,
  category: "prop",
  footprint: { width: 1, depth: 1 },
  blocksNavigation: true,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-4, 0, -4], [3, 19, 3]);
    const wood = c("hull.mid"), brass = c("brass.worn"), bright = c("gold.light");
    v.box(-4, 0, -4, 3, 0, 3, c("hull.dark")).box(-3, 1, -4, 2, 5, 2, wood).box(-3, 2, 3, 2, 4, 3, c("hull.light")).box(-1, 3, 3, 0, 3, 3, brass);
    v.box(-4, 6, -4, 3, 6, 3, c("hull.dark"));
    // The record, its label, and the crank at the side.
    v.cyl(0, 0.5, 3.2, 7, 7, c("eye.dark")).box(-1, 7, 0, 0, 7, 1, c("giant.cap"));
    v.box(3, 3, 0, 3, 3, 1, brass).box(3, 4, 1, 3, 4, 1, brass);
    // The neck comes up behind the box and bends over it.
    v.box(-1, 7, -4, 0, 10, -3, brass).box(2, 8, 0, 2, 8, 2, brass);

    // Its mouth is open to the front, wider with every step, and red inside.
    const horn = new Vol(ctx, [-4, 8, -4], [3, 19, 3]);
    const ring = (z: number, r: number, paint: number) => {
      for (let y = 8; y < 20; y++) for (let x = -4; x < 4; x++) if (Math.hypot(x + 0.5, y - 14.5) <= r) horn.set(x, y, z, paint);
    };
    for (const [z, r] of [[-4, 1.6], [-3, 1.6], [-2, 2.2], [-1, 2.9], [0, 3.6], [1, 4.3], [2, 4.6]] as const) ring(z, r, z > 1 ? bright : brass);
    for (const [z, r] of [[2, 3.3], [1, 2.7], [0, 2.1]] as const) ring(z, r, 0);
    ring(-1, 2.2, c("giant.cap_dark"));
    for (let z = 0; z < 2; z++) horn.each((x, y, at, was) => (at === z && was === brass && Math.hypot(x + 0.5, y - 14.5) <= (z ? 3.3 : 2.7) ? c("giant.cap") : -1));
    horn.box(-1, 11, -4, 0, 13, -3, brass);
    return { parts: [v.part("box"), horn.part("horn")] };
  },
} satisfies AssetSource;
