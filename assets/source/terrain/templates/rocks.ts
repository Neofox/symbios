// Rocks (plan 6): the large boulders and the sea stacks as block templates of stone, so the creature can
// quarry them. Each keeps its old prop's footprint and height.
//
// Style, from the voxel-look study (analysis/style-guide.md rule 2, BRIEF.md "Trees and terrain"):
// boulders and terrain are modelled at one voxel per block, deliberately chunky, in whole-block steps;
// one material, so the shape carries the read: one dominant mass, ledges that step out a block at a
// time, and a broken top. The seed shapes the silhouette only.
import { rng } from "../../../../apps/web/src/scene/voxel/grid.ts";
import { draft, finish, type BlockTemplate } from "./template.ts";

type Size = BlockTemplate["size"];

// Footprints and heights of the props these templates replace, from the asset catalog
// (assets/runtime/manifest.json) as it stood on 21 December 2026, before plan 6 deleted the props:
// the footprint is the catalog's, the height ceil(boundsMeters.max.y / 0.5 m).

/** prop.boulder: footprint 2 × 2, bounds max y 0.875 m. */
export const BOULDER: Readonly<Size> = { w: 2, h: 2, d: 2 };
/**
 * prop.sea_stack: footprint 6 × 6, bounds max y 8 m. The island export set the stack's pivot on the
 * seabed (each of the three stacks at layer 14 over a seabed whose top block is 13), so it stood 8 m,
 * 16 blocks, above the seabed; the asset's foot (bounds min y −1.5 m) lay buried under it.
 */
export const SEA_STACK: Readonly<Size> = { w: 6, h: 16, d: 6 };

/** The seed's stream for one kind of rock; the salt keeps two kinds built from one seed apart. */
const stream = (seed: number, salt: number) => rng((seed ^ salt) >>> 0);

/** A boulder two blocks a side: a full base under a crown missing up to two blocks, a stepped shoulder. */
export function boulder(seed: number): BlockTemplate {
  const r = stream(seed, 4801);
  const t = draft(BOULDER);
  const crown: [number, number][] = [];
  for (let z = 0; z < 2; z++)
    for (let x = 0; x < 2; x++) {
      t.set(x, 0, z, "stone");
      crown.push([x, z]);
    }
  for (let i = crown.length - 1; i > 0; i--) {
    const j = Math.floor(r() * (i + 1));
    [crown[i], crown[j]] = [crown[j]!, crown[i]!];
  }
  for (const [x, z] of crown.slice(Math.floor(r() * 3))) t.set(x, 1, z, "stone");
  return finish("boulder", t);
}

/**
 * A basalt-like sea stack in the shallows: strata two to four blocks thick, each a rounded rectangle a
 * little offset from the one below, so the pillar steps out in ledges: a six-block foot in the water,
 * a narrower body, a four-block waist and a slightly flared crown whose rim has broken away in places.
 * Every stratum covers the cell (3, 3), so the stack is one mass.
 */
export function seaStack(seed: number): BlockTemplate {
  const r = stream(seed, 4701);
  const { h } = SEA_STACK;
  const t = draft(SEA_STACK);
  const pick = <T>(xs: T[]): T => xs[Math.floor(r() * xs.length)]!;
  /** A stratum's extent along one axis: its width and the offsets that keep it in the footprint. */
  const span = (width: number): [number, number] => {
    const lo = pick(width === 6 ? [0] : width === 5 ? [0, 1] : [1, 2]);
    return [lo, lo + width - 1];
  };
  let crown: { x: [number, number]; z: [number, number]; y0: number } | undefined;
  for (let y0 = 0; y0 < h; ) {
    let y1 = y0 + 2 + Math.floor(r() * 3);
    if (h - y1 < 2) y1 = h;
    const mid = (y0 + y1) / 2 / h;
    const widths = mid < 0.25 ? [6] : mid < 0.5 ? [5, 6] : mid < 0.8 ? [4] : [5];
    const x = span(pick(widths));
    const z = span(pick(widths));
    // Cut the corners: one block off each where the stratum is four wide, three where it is wider.
    const cut = Math.min(x[1] - x[0], z[1] - z[0]) >= 4 ? 2 : 1;
    for (let y = y0; y < y1; y++)
      for (let cz = z[0]; cz <= z[1]; cz++)
        for (let cx = x[0]; cx <= x[1]; cx++) {
          const edge = Math.min(cx - x[0], x[1] - cx) + Math.min(cz - z[0], z[1] - cz);
          if (edge >= cut) t.set(cx, y, cz, "stone");
        }
    if (y1 === h) crown = { x, z, y0 };
    y0 = y1;
  }
  // The crown's rim breaks away a block at a time.
  if (crown && h - crown.y0 >= 2)
    for (let cz = crown.z[0]; cz <= crown.z[1]; cz++)
      for (let cx = crown.x[0]; cx <= crown.x[1]; cx++) {
        const rim = Math.min(cx - crown.x[0], crown.x[1] - cx) === 0 || Math.min(cz - crown.z[0], crown.z[1] - cz) === 0;
        if (rim && t.get(cx, h - 1, cz) !== undefined && r() < 0.35) t.set(cx, h - 1, cz, undefined);
      }
  return finish("sea_stack", t);
}
