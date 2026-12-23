// A ring of stones with crossed logs. It burns while the fire has wood, and leaves embers and charcoal.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "station.campfire",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 15, 7]);
    v.cyl(0, 0, 5.5, 0, 0, c("cave.deep"));
    // Nine stones, no two alike, with gaps between them.
    for (const [x, z, w, h, d, shade] of [
      [-3, -8, 4, 2, 3, "rock.dark"], [2, -7, 3, 1, 3, "fieldstone.face"], [5, -4, 2, 2, 4, "rock.deep"], [5, 1, 2, 1, 3, "fieldstone.face"],
      [1, 5, 4, 2, 2, "rock.dark"], [-4, 5, 4, 1, 2, "ruin.light"], [-7, 3, 2, 2, 3, "rock.deep"], [-8, -2, 3, 1, 4, "fieldstone.face"], [-7, -6, 3, 2, 3, "rock.dark"],
    ] as const) v.box(x, 0, z, x + w - 1, h, z + d - 1, c(shade));

    const logs = (into: Vol, bark: string, end: string) => {
      into.box(-5, 1, -1, 4, 2, 0, c(bark)).box(-5, 1, -1, -5, 2, 0, c(end)).box(4, 1, -1, 4, 2, 0, c(end));
      into.box(-1, 3, -5, 0, 4, 4, c(bark)).box(-1, 3, -5, 0, 4, -5, c(end)).box(-1, 3, 4, 0, 4, 4, c(end));
    };
    const idle = new Vol(ctx, [-8, 0, -8], [7, 15, 7]);
    idle.box(-2, 1, -2, 1, 1, 1, c("rock.deep")).box(-3, 1, 0, -3, 1, 1, c("cave.deep")).box(2, 1, -2, 2, 1, -2, c("cave.deep"));
    const working = new Vol(ctx, [-8, 0, -8], [7, 15, 7]);
    logs(working, "bark.mid", "wood.sap");
    working.box(-3, 1, -3, 2, 1, 2, c("carrot.orange"));
    working.cyl(0, 0, y => 3.4 - (y - 4) * 0.45, 4, 10, (x, y, z) => c(((x * 3 + y * 2 + z * 5) & 3) === 0 ? "lantern.glow" : y < 7 ? "glass.glow" : "carrot.orange"));
    working.box(-1, 11, -1, 0, 12, 0, c("carrot.orange")).box(2, 5, 1, 2, 8, 1, c("lantern.glow")).box(-3, 5, -2, -3, 7, -2, c("glass.glow"));
    const ready = new Vol(ctx, [-8, 0, -8], [7, 15, 7]);
    logs(ready, "cave.deep", "rock.deep");
    ready.box(-2, 1, -2, 1, 1, 1, c("giant.cap_dark"));
    return {
      parts: [
        v.part("ring"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", { hints: { variant: { station: "working" } } }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
