// What several kinds of food have in common: a bowl with something in it, a cup, and an egg.
import type { Vol } from "./kit.ts";

type Colour = (name: string) => number;

/** The room that a bowl or a cup takes, for a Vol. */
export const DISH = { min: [-3, -2, -3], max: [2, 2, 2] } as const;

/** A wooden bowl, six cells across. `fill` is what stands in it, `bits` swim on top. */
export function bowl(v: Vol, c: Colour, fill: number, bits: readonly [number, number, number][] = []): Vol {
  v.box(-2, -2, -2, 1, -2, 1, c("beam.dark"));
  v.box(-3, -1, -2, 2, 0, 1, c("beam.mid")).box(-2, -1, -3, 1, 0, 2, c("beam.mid"));
  v.box(-2, -1, -2, 1, -1, 1, c("beam.dark")).box(-2, 0, -2, 1, 0, 1, fill);
  // The rim catches the light on one side.
  v.box(-3, 0, -2, -3, 0, 1, c("plank.light")).box(-2, 0, -3, 1, 0, -3, c("plank.mid"));
  for (const [x, z, colour] of bits) v.set(x, 0, z, colour);
  return v;
}

/** A clay cup with a handle, four cells across. */
export function cup(v: Vol, c: Colour, fill: number): Vol {
  v.box(-2, -2, -2, 1, 1, 1, c("clay.mid"));
  for (const x of [-2, 1]) for (const z of [-2, 1]) v.box(x, -2, z, x, 1, z, c("clay.dark"));
  v.box(-1, 1, -1, 0, 1, 0, fill).box(-2, 1, -1, -2, 1, 0, c("clay.light"));
  v.box(2, -1, -1, 2, 0, 0, c("clay.dark"));
  return v;
}

/** An egg that stands on row `y`, four cells across and four high. */
export function egg(v: Vol, c: Colour, y: number): Vol {
  const shell = c("fur.belly"), shade = c("fur.mid"), light = c("cloth.cream");
  v.box(-2, y, -1, 1, y + 2, 0, shell).box(-1, y, -2, 0, y + 2, 1, shell);
  v.box(-2, y, -1, 1, y, 0, shade).box(-1, y, -2, 0, y, 1, shade);
  return v.box(-1, y + 3, -1, 0, y + 3, 0, light).box(-1, y + 2, 1, 0, y + 2, 1, light);
}
