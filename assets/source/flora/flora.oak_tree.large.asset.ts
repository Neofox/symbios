// Old oak with a forked crown and two harvestable twig piles at its foot.
import type { AssetSource, BuildContext, BuildResult } from "../../../apps/web/src/scene/voxel/asset.ts";
import { pick, Vol } from "../lib/kit.ts";
import { broadleaf } from "../lib/trees.ts";

/** The old oak, leafy or `bare` (the winter variant: trunk and branches, the twig piles kept). */
export function buildOak(ctx: BuildContext, bare: boolean): BuildResult {
  const oak = broadleaf(ctx, 23, 1.125, bare);
  // ---- twig piles (resource fill variants)
  const twigs = (seed: number, cx: number, cz: number) => {
    const v = new Vol(ctx, [cx - 6, 0, cz - 6], [cx + 6, 4, cz + 6]);
    const wood = pick(ctx, [["bark.light", 3], ["bark.mid", 2], ["plank.dark", 1]], seed);
    for (let i = 0; i < 7; i++) {
      const a = ctx.hash3(i, 0, 0, seed) * Math.PI;
      const len = 4 + ctx.hash3(i, 1, 0, seed) * 4;
      const y = i < 4 ? 0 : 1;
      const ox = (ctx.hash3(i, 2, 0, seed) - 0.5) * 4;
      const oz = (ctx.hash3(i, 3, 0, seed) - 0.5) * 4;
      for (let s = -len / 2; s <= len / 2; s += 0.5)
        v.set(Math.round(cx + ox + Math.cos(a) * s), y, Math.round(cz + oz + Math.sin(a) * s), wood);
    }
    return v;
  };
  return {
    parts: [
      ...oak.parts,
      twigs(301, 13, 9).part("twigs_partial", { hints: { variant: { fill: "partial" } } }),
      twigs(302, -12, 12).part("twigs_full", { hints: { variant: { fill: "full" } } }),
    ],
  };
}

export default {
  assetId: "flora.oak_tree.large",
  version: 3,
  category: "flora",
  footprint: { width: 4, depth: 4 },
  blocksNavigation: true,
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build: (ctx) => buildOak(ctx, false),
} satisfies AssetSource;
