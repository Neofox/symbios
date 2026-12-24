// A small stove of field stones set in clay, with round shoulders: a barred door in front, an iron hob, a
// crooked clay pipe, and split wood stacked at its side. It is the campfire's fire in the kiln's clothes.
// The tongues behind the door flicker as the campfire's do (render/fire.ts). `pipe` is where the smoke
// leaves: with it the fire is one behind a door, with a thin wisp and no sparks.
import type { AssetSource, PartDef } from "../../../apps/web/src/scene/voxel/asset.ts";
import { type V3, Vol } from "../lib/kit.ts";

export default {
  assetId: "station.stove",
  version: 1,
  category: "furniture",
  footprint: { width: 2, depth: 2 },
  blocksNavigation: true,
  provenance: { author: "symbios", tool: "symbios-voxel-pipeline" },
  build(ctx) {
    const c = ctx.c;
    const v = new Vol(ctx, [-8, 0, -8], [7, 31, 7]);
    const stones = ["fieldstone.face", "rock.mid", "fieldstone.edge", "fieldstone.face", "rock.dark"].map(c);
    const clay = c("clay.mid");
    /** Courses of stones, three high with their joint, each course set off from the one below. */
    const wall = (x: number, y: number, z: number) => {
      const course = Math.floor(y / 3), along = x + z + 40 + (course % 2) * 2 + (z > 3 ? 1 : 0);
      if (y % 3 === 2 || along % 4 === 3) return clay;
      return stones[Math.floor(ctx.hash3(course, Math.floor(along / 4), z > 3 ? 1 : x > 0 ? 2 : 3, 77) * stones.length)]!;
    };
    // The body stands left of the middle, x -7 to 3, on a slab. Its corners and shoulders are round.
    v.box(-8, 0, -7, 4, 1, 6, c("rock.dark")).box(-8, 1, 6, 4, 1, 6, c("fieldstone.face"));
    const round = (y0: number, y1: number, less: number) => {
      v.box(-7 + less, y0, -5 + less, 3 - less, y1, 4 - less, wall);
      v.box(-6 + less, y0, -6 + less, 2 - less, y1, 5 - less, wall);
    };
    round(2, 13, 0);
    round(14, 14, 1);
    round(15, 15, 2);
    // The firebox, with an iron frame around its mouth and a sill for the ashes.
    v.box(-5, 3, 5, 1, 10, 5, c("iron.mid")).set(-5, 10, 5, clay);
    v.set(1, 10, 5, clay);
    v.box(-4, 4, 0, 0, 9, 5, 0).box(-4, 4, 0, 0, 9, 0, c("cave.deep")).box(-4, 3, 1, 0, 3, 5, c("cave.dark"));
    for (const x of [-5, 1]) v.box(x, 4, 1, x, 9, 4, c("cave.dark"));
    v.box(-4, 10, 1, 0, 10, 4, c("cave.dark")).box(-4, 2, 6, 0, 2, 6, c("iron.light"));
    // The hob: an iron plate let into the top, with a ring in it.
    v.box(-5, 16, -1, 1, 16, 3, c("iron.mid")).box(-3, 16, 0, -1, 16, 2, c("rock.deep"));
    // The pipe goes up at the back, takes a step to the side and ends in a wide mouth.
    const pipe = (x: number, y0: number, y1: number, r = 1.6) => v.cyl(x, -3, r, y0, y1, (_x, y) => c(y % 5 === 1 ? "clay.light" : "clay.brick"));
    pipe(-2, 15, 22);
    v.box(-4, 21, -4, 1, 23, -3, c("clay.brick")).box(-4, 21, -4, -4, 21, -3, 0);
    pipe(0, 23, 29);
    v.cyl(0, -3, 2.3, 30, 31, c("clay.light")).cyl(0, -3, 1.2, 30, 31, 0).cyl(0, -3, 1.2, 29, 29, c("cave.deep"));

    // Split logs beside it, their fresh ends to the front.
    for (const [y, z0, z1, way] of [[0, -6, 5, 0], [3, -5, 4, 1], [6, -6, 5, 0], [9, -4, 3, 1]] as const) {
      const log = (x: number, dy: number, bark: boolean) => v.box(x, y + dy, z0, x, y + dy, z1, (_x, _y, z) => c(z === z1 || z === z0 ? "wood.sap" : bark ? "bark.mid" : "bark.light"));
      for (let dy = 0; dy < 3; dy++) for (let x = 5; x <= 7; x++) {
        // A quarter of a trunk: the round side is bark, and the split one is pale.
        const missing = way ? x === 7 && dy === 2 : x === 5 && dy === 2;
        if (!missing) log(x, dy, dy === 0 || (way ? x === 7 : x === 5));
      }
    }

    /** The door with its cross of bars, a hinge on the left and a brass knob on the right. */
    const door = (part: Vol) => {
      part.box(-2, 4, 6, -2, 9, 6, c("iron.mid")).box(-4, 7, 6, 0, 7, 6, c("iron.mid"));
      part.box(-5, 3, 6, 1, 3, 6, c("iron.light")).box(-5, 10, 6, 1, 10, 6, c("iron.light")).box(-5, 4, 6, -5, 9, 6, c("iron.light")).box(1, 4, 6, 1, 9, 6, c("iron.light"));
      part.set(-5, 10, 6, 0);
      part.set(1, 10, 6, 0);
      part.set(1, 7, 7, c("brass.worn"));
    };
    const idle = new Vol(ctx, [-8, 0, 0], [7, 16, 7]);
    door(idle);
    // Kindling is laid, and waits.
    idle.box(-4, 4, 3, 0, 4, 3, c("bark.dark")).box(-3, 5, 2, -1, 5, 4, c("bark.mid"));

    const working = new Vol(ctx, [-8, 0, 0], [7, 16, 7]);
    door(working);
    working.box(-4, 4, 1, 0, 9, 1, c("ember")).box(-3, 5, 1, -1, 8, 1, c("flame.deep"));
    working.box(-4, 4, 2, 0, 4, 4, c("ember")).box(-3, 4, 4, -2, 4, 5, c("flame.deep")).set(0, 4, 5, c("flame.deep"));
    // The ring of the hob is hot.
    working.box(-3, 16, 0, -1, 16, 2, c("ember")).set(-2, 16, 1, c("flame.deep"));
    const tongue = (name: string, at: V3, high: number, wide: number): PartDef => {
      const t = new Vol(ctx, [-3, 0, -3], [2, high, 2]);
      t.cyl(0, 0, (y) => Math.max(0.75, wide * (1 - (y / high) ** 1.4)), 0, high - 1, (_x, y) => {
        const up = y / high;
        return c(up < 0.2 ? "flame.deep" : up < 0.4 ? "flame.mid" : up < 0.7 ? "lantern.glow" : "flame.mid");
      });
      return t.part(name, { at });
    };

    const ready = new Vol(ctx, [-8, 0, 0], [7, 16, 7]);
    // The door stands open against the wall. In the box lies charcoal, some of it still red.
    ready.box(-6, 3, 6, -6, 10, 6, c("iron.light")).box(-7, 3, 6, -7, 10, 7, c("iron.mid")).box(-7, 5, 7, -7, 8, 7, c("cave.dark")).set(-7, 7, 7, c("brass.worn"));
    ready.box(-4, 4, 1, 0, 4, 4, c("ruin.mid")).box(-4, 5, 2, -2, 6, 3, c("cave.deep")).box(-1, 5, 1, 0, 5, 3, c("rock.deep")).box(-2, 5, 4, -1, 5, 4, c("cave.deep"));
    ready.set(-3, 7, 2, c("rock.deep"));
    ready.set(-1, 5, 2, c("ember"));
    ready.set(-3, 5, 4, c("ember"));
    ready.box(-3, 3, 6, -2, 3, 6, c("cave.deep")).set(0, 3, 6, c("rock.deep"));
    return {
      parts: [
        v.part("stove"),
        idle.part("idle", { hints: { variant: { station: "idle" } } }),
        working.part("working", {
          hints: { variant: { station: "working" } },
          children: [
            tongue("tongue_1", [-2, 4, 3], 5, 1.7), tongue("tongue_2", [-3, 4, 4], 4, 1.2), tongue("tongue_3", [0, 4, 3], 4, 1.2),
            { name: "pipe", at: [0, 32, -3] },
            { name: "flame", at: [-1.5, 6, 7.5], hints: { light: { color: "#ff9c4a", intensity: 7, distance: 9 } } },
          ],
        }),
        ready.part("ready", { hints: { variant: { station: "ready" } } }),
      ],
    };
  },
} satisfies AssetSource;
