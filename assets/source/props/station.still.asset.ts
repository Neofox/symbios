// Glazed fermenting crock with a copper swan neck and a small stoppered receiver.
import type { AssetSource } from "../../../apps/web/src/scene/voxel/asset.ts";
import { Vol } from "../lib/kit.ts";

export default {
  assetId: "station.still",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 23, 7]);
    v.box(-8, 0, -6, 7, 1, 5, c("hull.dark")).box(-8, 2, -6, 7, 2, 5, c("plank.mid"));
    for (const x of [-6, 5]) v.box(x, 1, 5, x, 2, 5, c("iron.light"));
    // Rounded clay belly, impressed ribs, neck and cap.
    v.cyl(-2, -1, y => y < 5 ? 4 : y < 13 ? 5.8 : y < 15 ? 5 : y < 17 ? 4 : 3, 3, 18,
      (_x, y) => c(y === 5 || y === 12 ? "clay.dark" : y === 8 || y === 14 ? "clay.light" : "clay.brick"));
    v.cyl(-2, -1, 3.1, 19, 19, c("ore.copper"));
    v.box(-3, 20, -2, -2, 23, -1, c("ore.copper")).box(-1, 22, -2, 6, 23, -1, c("brass.worn"));
    v.box(5, 21, 0, 6, 22, 2, c("ore.copper")).box(5, 10, 1, 6, 20, 2, c("brass.worn"));
    for (const y of [12, 19]) v.box(4, y, 0, 7, y + 1, 3, c("ore.verdigris"));
    v.cyl(6, 2, 2.1, 3, 4, c("iron.mid")).cyl(6, 2, 1.8, 9, 10, c("iron.light"));
    v.box(-4, 7, 5, -1, 11, 5, c("brass.worn"));
    const idle = new Vol(ctx, [-7, 5, -6], [7, 21, 6]);
    idle.cyl(-2, -1, 3.7, 18, 18, c("brass.worn")).cyl(-2, -1, 3, 18, 18, 0);
    idle.box(-3, 8, 6, -2, 10, 6, c("rock.deep")).cyl(6, 2, 2.2, 5, 8, c("glass.day"));
    const working = new Vol(ctx, [-7, 5, -6], [7, 21, 6]);
    working.box(-3, 8, 6, -2, 10, 6, c("lantern.glow"));
    working.cyl(6, 2, 2.2, 5, 8, (_x, y) => c(y === 5 ? "giant.cap" : y === 6 ? "cloth.cream" : "glass.day"));
    // Foam rises around the rim and drips down the front.
    working.set(6, 8, 3, c("cloth.cream"));
    working.cyl(-2, -1, 4.2, 17, 18, c("straw.mid")).cyl(-2, -1, 3, 17, 18, 0);
    working.box(-5, 18, 1, -3, 19, 2, c("cloth.cream")).box(-4, 15, 3, -3, 17, 3, c("trim.cream"));
    working.box(-6, 18, -4, -5, 19, -2, c("cloth.cream"));
    const ready = new Vol(ctx, [-7, 5, -6], [7, 21, 7]);
    ready.box(-3, 8, 6, -2, 10, 6, c("rune.glow")).box(-5, 9, 7, 0, 9, 7, c("rune.dim"));
    ready.cyl(6, 2, 2.2, 5, 8, c("giant.cap_dark")).cyl(6, 2, 2.2, 8, 8, c("trim.cream"));
    ready.box(5, 6, 4, 6, 7, 4, c("cloth.cream"));
    ready.cyl(-2, -1, 4.2, 17, 18, c("rune.dim")).cyl(-2, -1, 3, 17, 18, 0);
    ready.box(-3, 15, 3, -2, 17, 3, c("rune.glow"));
    return {
      parts: [
        v.part("still"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", { hints: { variant: { station: "working" } } }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
