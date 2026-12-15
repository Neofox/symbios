// Beehive kiln. A corbelled firebox rises to a blackened flue with a ceramic collar.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "station.kiln",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 23, 7]);
    v.cyl(0, 0, 8, 0, 1, c("rock.deep")).cyl(0, 0, 7.8, 2, 3, c("fieldstone.face"));
    v.cyl(0, 0, y => y < 11 ? 7.6 : y < 13 ? 7 : y < 15 ? 6 : y < 17 ? 5 : 3.5, 4, 18,
      (x, y, z) => c(y === 10 || y === 16 ? "clay.dark" :
        ((x + z + (y >> 1) * 3) & 7) < 2 ? "clay.mid" : "clay.brick"));
    v.cyl(0, 0, 3.2, 19, 19, c("rock.dark")).cyl(0, 0, 4.1, 22, 23, c("clay.light"));
    v.cyl(0, 0, 2.3, 22, 23, 0);
    for (const x of [-5, 3]) {
      v.box(x, 2, 4, x + 1, 8, 7, c("clay.light"));
      v.box(x, 4, 7, x + 1, 4, 7, c("clay.dark"));
    }
    v.box(-4, 9, 4, 3, 10, 7, c("clay.light")).box(-1, 9, 6, 0, 11, 7, c("ruin.light"));
    v.box(-3, 3, 3, 2, 8, 7, 0).box(-3, 3, 3, 2, 8, 3, c("cave.deep"));
    v.box(-5, 1, 5, 4, 2, 7, c("rock.dark"));
    // Shutters on both cheeks and a coloured cap read from the far side, too.
    for (const x of [-8, 7]) v.box(x, 6, -2, x, 7, 1, 0);
    v.cyl(0, 0, 2.3, 21, 21, c("cave.deep"));

    const idle = new Vol(ctx, [-8, 3, -4], [7, 21, 7]);
    idle.box(-3, 3, 5, 2, 8, 6, c("iron.mid")).box(-2, 4, 7, 1, 4, 7, c("iron.light"));
    idle.box(-1, 6, 7, 0, 6, 7, c("brass.worn"));
    const working = new Vol(ctx, [-8, 3, -4], [7, 23, 7]);
    working.box(-3, 3, 4, 2, 8, 5, c("giant.cap_dark"));
    working.box(-3, 3, 6, 2, 5, 6, c("carrot.orange")).box(-2, 6, 6, -1, 8, 6, c("glass.glow"));
    working.box(1, 6, 6, 1, 7, 6, c("glass.glow")).box(-2, 3, 7, 1, 4, 7, c("lantern.glow"));
    working.box(-1, 5, 7, -1, 6, 7, c("lantern.glow"));
    working.cyl(0, 0, 2.2, 22, 22, c("glass.glow"));
    const ready = new Vol(ctx, [-8, 3, -4], [7, 23, 7]);
    ready.box(-3, 3, 4, 2, 3, 7, c("iron.light")).box(-2, 4, 4, 1, 5, 6, c("ruin.light"));
    ready.box(-3, 6, 4, 2, 6, 7, c("cloth.blue")).box(-1, 6, 7, 0, 6, 7, c("rune.glow"));
    ready.cyl(0, 0, 2.2, 22, 23, c("rune.dim")).cyl(0, 0, 1, 23, 23, c("rune.glow"));
    for (const [part, shade] of [[idle, "iron.mid"], [working, "glass.glow"], [ready, "rune.dim"]] as const) {
      for (const x of [-8, 7]) part.box(x, 6, -2, x, 7, 1, c(shade));
      part.cyl(0, 0, 3.2, 20, 21, c(shade)).cyl(0, 0, 2.3, 21, 21, 0);
    }
    return {
      parts: [
        v.part("kiln"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", { hints: { variant: { station: "working" } } }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
