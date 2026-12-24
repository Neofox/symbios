// Shells in a row on threads from a bent twig. Each thread is a part `swing_n` that hangs from its upper
// end, and the renderer lets it swing (render/wind.ts).
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "furniture.wind_chime",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 1 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -4], [7, 27, 3]);
    v.box(-8, 0, -3, -4, 1, 2, c("rock.dark")).box(-7, 0, -4, -5, 0, 3, c("rock.mid")).box(-7, 2, -2, -5, 2, 1, c("rock.mid"));
    // The twig goes up on the left, bends over, and hangs down a little at its end.
    v.box(-7, 2, -1, -6, 17, 0, c("bark.mid")).box(-7, 18, -1, -6, 21, 0, c("bark.light")).box(-6, 22, -1, -5, 23, 0, c("bark.light")).box(-5, 24, -1, -3, 25, 0, c("bark.light"));
    v.box(-3, 25, -1, 3, 26, -1, c("bark.light")).box(-2, 25, 0, 3, 25, 0, c("bark.mid")).box(4, 24, -1, 5, 25, -1, c("bark.light")).box(6, 23, -1, 7, 24, -1, c("bark.mid"));
    v.box(-8, 12, 0, -8, 13, 0, c("bark.mid")).set(-8, 14, 1, c("sprout.mid"));
    v.set(0, 27, -1, c("sprout.light"));
    v.set(1, 27, -1, c("sprout.mid"));
    /** A thread with shells on it, each from its upper end down. */
    const thread = (name: string, x: number, y: number, long: number, shells: readonly (readonly [down: number, colour: string, wide: boolean])[]) => {
      const t = new Vol(ctx, [-1, -long, 0], [1, 0, 0]);
      t.box(0, -long, 0, 0, 0, 0, c("rope.mid"));
      for (const [down, colour, wide] of shells) {
        t.box(0, -down - 1, 0, 0, -down, 0, c(colour)).box(-1, -down - 1, 0, 1, -down - 1, 0, c(colour));
        if (wide) t.box(-1, -down - 2, 0, 1, -down - 2, 0, c(colour));
      }
      return t.part(name, { at: [x, y, -1] });
    };
    return {
      parts: [
        v.part("stand"),
        thread("swing_1", -3, 23, 11, [[4, "cloth.cream", true], [9, "glass.day", false]]),
        thread("swing_2", 0, 24, 16, [[6, "cheek.blush", true], [13, "cloth.cream", true]]),
        thread("swing_3", 3, 24, 11, [[3, "glass.sea", false], [8, "cloth.cream", true]]),
        thread("swing_4", 6, 22, 13, [[5, "cloth.cream", false], [10, "cheek.blush", true]]),
      ],
    };
  },
} satisfies AssetSource;
