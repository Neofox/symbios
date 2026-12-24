// A parasol for the beach, yellow and white. One can stand under it, and walk through where it stands, so it does
// not block the way.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.parasol",
  version: 1,
  category: "prop",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: false,
  lods: [],
  provenance: { author: "symbios-3d-lead", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 39, 7]);
    v.box(-3, 0, -3, 2, 0, 2, c("rock.mid")).box(-2, 1, -2, 1, 2, 1, c("rock.light"));
    v.box(-1, 3, -1, 0, 34, 0, (_x, y) => c(y === 14 || y === 15 ? "brass.worn" : "wood.sap"));

    // Eight fields by turns around the pole, on a roof that steps up to its knob. Those at the corners are the white ones.
    const field = (x: number, z: number) => {
      const [far, near] = [Math.abs(x + 0.5), Math.abs(z + 0.5)].sort((p, q) => q - p) as [number, number];
      return near / far > 0.45 ? 1 : 0;
    };
    const roof = new Vol(ctx, [-8, 30, -8], [7, 39, 7]);
    const paint = (x: number, _y: number, z: number) => c(field(x, z) ? "cloth.cream" : "hive.mid");
    for (const [y, r] of [[32, 8.4], [33, 8.4], [34, 7.2], [35, 5.8], [36, 4.2], [37, 2.6]] as const) roof.cyl(0, 0, r, y, y, paint);
    // Hollow below, so that one sees its ribs from underneath.
    for (const [y, r] of [[32, 7.2], [33, 5.8], [34, 4.2]] as const) roof.cyl(0, 0, r, y, y, 0);
    // The edge hangs down in flaps, one to each field.
    roof.cyl(0, 0, 8.4, 31, 31, (x, y, z) => (field(x, z) ? -1 : paint(x, y, z))).cyl(0, 0, 7.2, 31, 31, 0);
    roof.box(-1, 38, -1, 0, 39, 0, c("giant.cap"));
    return { parts: [v.part("stand"), roof.part("roof")] };
  },
} satisfies AssetSource;
