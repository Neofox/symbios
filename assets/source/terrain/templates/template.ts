// Block templates (plan 6): small structures of whole blocks that the island export stamps into the
// terrain, in place of the old decorative props. A template is authored in its own frame, x across,
// z deep and y up from the first cell above the ground, and a stamp places it at an anchor with one of
// the kernel's quarter turns. Not an asset: build-assets compiles only *.asset.ts and *.terrain.ts.

/** A quarter turn: the yaw r·π/2 about +Y that the kernel and the viewer apply (yaw 0 faces +Z, π/2 faces +X). */
export type Rotation = 0 | 1 | 2 | 3;

/** One block, in local cells; y 0 is the first cell above the ground. */
export interface TemplateCell {
  x: number;
  y: number;
  z: number;
  material: string;
}

/**
 * A placed object. (x, y, z) is its place cell (PlaceParams.cell, the anchor of its box). stampObjects moves
 * it as it moves a block, which is exact for a one-block object such as a ladder; a wider object's anchor is
 * its box's minimum corner, which a quarter turn moves to another corner of the box.
 */
export interface TemplateObject {
  itemType: string;
  x: number;
  y: number;
  z: number;
  rotation: Rotation;
}

/**
 * Cells in (y, z, x) order. `size` is the footprint a stamp anchors and turns, w across x and d along z,
 * and the height h up y. It bounds the cells, except a roof's overhang, which may reach one block past
 * the footprint on each side (the cottage's eaves, at x −1 and w, z −1 and d); a stamp turns those about
 * the footprint's centre like any other cell.
 */
export interface BlockTemplate {
  id: string;
  size: { w: number; h: number; d: number };
  cells: TemplateCell[];
  objects: TemplateObject[];
}

/**
 * A template placed in the world. The anchor is the world block of the rotated footprint's minimum-x,
 * minimum-z corner on the template's base layer, as Construction.anchor is. `foundation` is the material
 * that fills each stamped column below the base layer down to the terrain surface, so nothing floats on
 * uneven ground; the export applies it (it needs the terrain), and stampCells returns the template's own
 * cells only.
 */
export interface Stamp {
  template: BlockTemplate;
  anchor: { x: number; y: number; z: number };
  rotation: Rotation;
  foundation?: string;
}

/**
 * The world (x, z) of a local cell under a stamp: the cell's centre turned about the footprint's centre by
 * the stamp's yaw, (x, z) → (z, −x) per quarter turn, then set in the rotated footprint at the anchor. This
 * is internal/world/blocknav.go's assetBox and internal/world/ladder.go's ladderBacks convention.
 */
function placer(s: Stamp): (x: number, z: number) => { x: number; z: number } {
  const { w, d } = s.template.size;
  const { x: ax, z: az } = s.anchor;
  switch (s.rotation) {
    case 0:
      return (x, z) => ({ x: ax + x, z: az + z });
    case 1:
      return (x, z) => ({ x: ax + z, z: az + w - 1 - x });
    case 2:
      return (x, z) => ({ x: ax + w - 1 - x, z: az + d - 1 - z });
    case 3:
      return (x, z) => ({ x: ax + d - 1 - z, z: az + x });
    default:
      throw new Error(`template ${s.template.id}: rotation ${String(s.rotation)} is not a quarter turn`);
  }
}

/** The template's cells in world blocks, in the template's order. */
export function stampCells(s: Stamp): TemplateCell[] {
  const place = placer(s);
  return s.template.cells.map(c => ({ ...place(c.x, c.z), y: s.anchor.y + c.y, material: c.material }));
}

/** The template's objects in world blocks, each turned by the stamp's rotation as well. */
export function stampObjects(s: Stamp): TemplateObject[] {
  const place = placer(s);
  return s.template.objects.map(o => ({ itemType: o.itemType, ...place(o.x, o.z), y: s.anchor.y + o.y, rotation: ((o.rotation + s.rotation) & 3) as Rotation }));
}

/** A template being built: one material per cell, or none. Writing outside the size is a builder error. */
export interface Draft {
  readonly size: { w: number; h: number; d: number };
  get(x: number, y: number, z: number): string | undefined;
  set(x: number, y: number, z: number, material: string | undefined): void;
}

export function draft(size: { w: number; h: number; d: number }): Draft {
  const { w, h, d } = size;
  const grid: (string | undefined)[] = new Array<string | undefined>(w * h * d).fill(undefined);
  const inside = (x: number, y: number, z: number) => Number.isInteger(x) && Number.isInteger(y) && Number.isInteger(z) && x >= 0 && y >= 0 && z >= 0 && x < w && y < h && z < d;
  return {
    size: { w, h, d },
    get: (x, y, z) => (inside(x, y, z) ? grid[x + w * (z + d * y)] : undefined),
    set(x, y, z, material) {
      if (!inside(x, y, z)) throw new Error(`template cell ${x},${y},${z} is outside ${w} × ${h} × ${d}`);
      grid[x + w * (z + d * y)] = material;
    },
  };
}

/** The finished template, its cells in (y, z, x) order. */
export function finish(id: string, t: Draft): BlockTemplate {
  const cells: TemplateCell[] = [];
  for (let y = 0; y < t.size.h; y++)
    for (let z = 0; z < t.size.d; z++)
      for (let x = 0; x < t.size.w; x++) {
        const material = t.get(x, y, z);
        if (material !== undefined) cells.push({ x, y, z, material });
      }
  return { id, size: { ...t.size }, cells, objects: [] };
}
