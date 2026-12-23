// A ring of stones with crossed logs. It burns while the fire has wood, and leaves embers and charcoal.
// Each tongue of the flames is a part of its own that stands on the logs, and the renderer lets them
// flicker (render/fire.ts). The light comes from the part `flame` and goes out with the fire.
import type { AssetSource, PartDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { type V3, Vol } from "../lib/kit.ts";

export default {
  assetId: "station.campfire",
  version: 2,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 4, 7]);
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
    const idle = new Vol(ctx, [-8, 0, -8], [7, 4, 7]);
    idle.box(-2, 1, -2, 1, 1, 1, c("rock.deep")).box(-3, 1, 0, -3, 1, 1, c("cave.deep")).box(2, 1, -2, 2, 1, -2, c("cave.deep"));

    const working = new Vol(ctx, [-8, 0, -8], [7, 5, 7]);
    logs(working, "bark.mid", "wood.sap");
    // Where they cross they are charred, over a bed of embers.
    working.box(-2, 2, -1, 1, 2, 0, c("cave.deep")).box(-1, 3, -2, 0, 4, 1, c("cave.deep"));
    working.box(-3, 1, -3, 2, 1, -2, c("ember")).box(-3, 1, 1, 2, 1, 2, c("flame.deep")).box(-2, 1, -4, 0, 1, -4, c("flame.deep"));

    /** Pointed, brightest in the middle of its height, and reddest at the tip. */
    const tongue = (name: string, at: V3, high: number, wide: number): PartDef => {
      const t = new Vol(ctx, [-4, 0, -4], [3, high + 1, 3]);
      t.cyl(0, 0, (y) => Math.max(0.75, wide * (1 - (y / high) ** 1.4)), 0, high - 1, (_x, y) => {
        const up = y / high;
        return c(up < 0.16 ? "flame.deep" : up < 0.3 ? "flame.mid" : up < 0.58 ? "lantern.glow" : up < 0.72 ? "glass.glow" : up < 0.88 ? "flame.mid" : "flame.deep");
      });
      t.box(-1, high, 0, -1, high + (high > 7 ? 1 : 0), 0, c("flame.deep"));
      return t.part(name, { at });
    };

    const ready = new Vol(ctx, [-8, 0, -8], [7, 4, 7]);
    logs(ready, "cave.deep", "rock.deep");
    ready.box(-3, 1, -3, 2, 1, 2, c("rock.mid")).box(-2, 1, 1, 0, 1, 2, c("ember")).box(1, 1, -3, 1, 1, -2, c("ember"));
    ready.box(-5, 1, -1, 4, 2, 0, c("cave.deep"));
    return {
      parts: [
        v.part("ring"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", {
          hints: { variant: { station: "working" } },
          children: [
            tongue("tongue_1", [0, 4, 0], 11, 2.8), tongue("tongue_2", [-3, 2, 1], 8, 1.7), tongue("tongue_3", [3, 2, -1], 9, 1.7),
            tongue("tongue_4", [1, 2, 3], 7, 1.6), tongue("tongue_5", [-1, 2, -3], 7, 1.6),
            { name: "flame", at: [0, 10, 0], hints: { light: { color: "#ff9c4a", intensity: 9, distance: 10 } } },
          ],
        }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
