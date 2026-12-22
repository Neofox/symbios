// Plan 6, gate 1 for the ruins and rocks: the block templates that replace the old ruin and rock props.
// Each size is the old asset's catalog footprint and height (ceil(bounds max y / 0.5 m)), written here as a
// literal because Task 8 deletes those assets: nothing here reads the catalog.
import { describe, expect, it } from "vitest";
import { boulder, seaStack } from "../../../../../assets/source/terrain/templates/rocks.ts";
import { ruinedArch, ruinWall, stoneAltar, watchtower } from "../../../../../assets/source/terrain/templates/ruins.ts";
import { stampCells, stampObjects, type BlockTemplate, type Rotation, type TemplateCell } from "../../../../../assets/source/terrain/templates/template.ts";

/** The island stamps dozens of templates, so every property holds over a spread of seeds. */
const SEEDS = [...Array.from({ length: 40 }, (_, i) => i), 20261207, 2 ** 31 - 1, 2 ** 32 - 1];

interface Builder {
  build: (seed: number) => BlockTemplate;
  size: { w: number; h: number; d: number };
}
const RUINS: Record<string, Builder> = {
  // prop.ruin_wall: footprint 6 × 2, bounds max y 1.625 m.
  ruinWall: { build: ruinWall, size: { w: 6, h: 4, d: 2 } },
  // prop.watchtower_ruin: footprint 10 × 10, bounds max y 7 m.
  watchtower: { build: watchtower, size: { w: 10, h: 14, d: 10 } },
  // prop.ruined_arch: footprint 12 × 4, bounds max y 4.625 m.
  ruinedArch: { build: ruinedArch, size: { w: 12, h: 10, d: 4 } },
  // prop.stone_altar: footprint 4 × 2, bounds max y 0.9375 m.
  stoneAltar: { build: stoneAltar, size: { w: 4, h: 2, d: 2 } },
};
const ROCKS: Record<string, Builder> = {
  // prop.boulder: footprint 2 × 2, bounds max y 0.875 m.
  boulder: { build: boulder, size: { w: 2, h: 2, d: 2 } },
  // prop.sea_stack: footprint 6 × 6, bounds max y 8 m above its pivot, which the export sets on the seabed.
  seaStack: { build: seaStack, size: { w: 6, h: 16, d: 6 } },
};
const ALL: Record<string, Builder> = { ...RUINS, ...ROCKS };

const RUIN_MATERIALS = new Set(["cut_stone", "stone_wall", "cobble"]);
/** Standing masonry; cobble is rubble and fallen blocks. */
const MASONRY = new Set(["cut_stone", "stone_wall"]);

/** A template read back from its cells. Outside its footprint and above its height is open air; below y 0 is ground. */
class Solid {
  readonly t: BlockTemplate;
  readonly #cells = new Map<string, string>();
  constructor(t: BlockTemplate) {
    this.t = t;
    for (const c of t.cells) this.#cells.set(`${c.x},${c.y},${c.z}`, c.material);
  }
  material(x: number, y: number, z: number): string | undefined {
    return this.#cells.get(`${x},${y},${z}`);
  }
  solid(x: number, y: number, z: number): boolean {
    return y < 0 || this.#cells.has(`${x},${y},${z}`);
  }
  inFootprint(x: number, z: number): boolean {
    return x >= 0 && z >= 0 && x < this.t.size.w && z < this.t.size.d;
  }
  /** One above the column's highest cell, or 0 for an empty column. */
  top(x: number, z: number): number {
    let top = 0;
    for (const c of this.t.cells) if (c.x === x && c.z === z) top = Math.max(top, c.y + 1);
    return top;
  }
  masonry(x: number, z: number): boolean {
    return this.t.cells.some(c => c.x === x && c.z === z && MASONRY.has(c.material));
  }
  /** A creature's feet cell: solid floor below and the cell plus the three above clear (internal/world/blocknav.go). */
  standable(x: number, y: number, z: number): boolean {
    if (y < 0 || !this.solid(x, y - 1, z)) return false;
    for (let k = 0; k < 4; k++) if (this.solid(x, y + k, z)) return false;
    return true;
  }
  /** Cells of air at y 0 inside the masonry: masonry lies on all four sides along its row and column. */
  enclosed(x: number, z: number): boolean {
    const { w, d } = this.t.size;
    const any = (xs: number[], zs: number[]) => xs.some(a => zs.some(b => this.masonry(a, b)));
    const range = (a: number, b: number) => Array.from({ length: Math.max(0, b - a) }, (_, i) => a + i);
    return any(range(0, x), [z]) && any(range(x + 1, w), [z]) && any([x], range(0, z)) && any([x], range(z + 1, d));
  }
}

const N4: [number, number][] = [
  [0, -1],
  [1, 0],
  [0, 1],
  [-1, 0],
];

describe("block templates", () => {
  it("keeps each old asset's footprint and height", () => {
    for (const [name, b] of Object.entries(ALL)) for (const seed of SEEDS) expect(b.build(seed).size, `${name} seed ${seed}`).toEqual(b.size);
  });

  it("places every cell once, on an integer cell inside its size", () => {
    for (const [name, b] of Object.entries(ALL))
      for (const seed of SEEDS) {
        const t = b.build(seed);
        const seen = new Set<string>();
        for (const c of t.cells) {
          const at = `${name} seed ${seed} cell ${c.x},${c.y},${c.z}`;
          expect([c.x, c.y, c.z].every(Number.isInteger), at).toBe(true);
          expect(c.x >= 0 && c.x < t.size.w && c.y >= 0 && c.y < t.size.h && c.z >= 0 && c.z < t.size.d, at).toBe(true);
          expect(seen.has(`${c.x},${c.y},${c.z}`), at).toBe(false);
          seen.add(`${c.x},${c.y},${c.z}`);
        }
        expect(t.cells.length, `${name} seed ${seed}`).toBeGreaterThan(0);
        expect(t.objects, `${name} seed ${seed}`).toEqual([]);
      }
  });

  it("rests every cell on the ground through other cells, so nothing floats", () => {
    for (const [name, b] of Object.entries(ALL))
      for (const seed of SEEDS) {
        const t = b.build(seed);
        const s = new Solid(t);
        const queue = t.cells.filter(c => c.y === 0);
        const held = new Set(queue.map(c => `${c.x},${c.y},${c.z}`));
        while (queue.length > 0) {
          const c = queue.pop()!;
          for (const [dx, dy, dz] of [[1, 0, 0], [-1, 0, 0], [0, 1, 0], [0, -1, 0], [0, 0, 1], [0, 0, -1]] as const) {
            const k = `${c.x + dx},${c.y + dy},${c.z + dz}`;
            const m = s.material(c.x + dx, c.y + dy, c.z + dz);
            if (m !== undefined && !held.has(k)) {
              held.add(k);
              queue.push({ x: c.x + dx, y: c.y + dy, z: c.z + dz, material: m });
            }
          }
        }
        expect(t.cells.filter(c => !held.has(`${c.x},${c.y},${c.z}`)), `${name} seed ${seed}`).toEqual([]);
      }
  });

  it("builds the ruins from cut stone, stone wall and cobble, and the rocks from stone only", () => {
    for (const seed of SEEDS) {
      for (const [name, b] of Object.entries(RUINS)) for (const c of b.build(seed).cells) expect(RUIN_MATERIALS.has(c.material), `${name} seed ${seed} ${c.material}`).toBe(true);
      for (const [name, b] of Object.entries(ROCKS)) for (const c of b.build(seed).cells) expect(c.material, `${name} seed ${seed}`).toBe("stone");
    }
  });

  it("is deterministic per seed, and the seed changes the build", () => {
    for (const [name, b] of Object.entries(ALL)) {
      for (const seed of SEEDS) expect(b.build(seed), `${name} seed ${seed}`).toEqual(b.build(seed));
      const distinct = new Set(SEEDS.map(seed => JSON.stringify(b.build(seed).cells)));
      expect(distinct.size, name).toBeGreaterThan(1);
    }
  });

  it("offers cut stone at ground level on every ruin wall, for salvage", () => {
    for (const seed of SEEDS) {
      const t = ruinWall(seed);
      const s = new Solid(t);
      const exposed = t.cells.filter(c => c.y === 0 && c.material === "cut_stone" && N4.some(([dx, dz]) => !s.solid(c.x + dx, 0, c.z + dz)));
      expect(exposed.length, `seed ${seed}`).toBeGreaterThan(0);
    }
  });

  it("drains the watchtower's interior through a ground-level opening", () => {
    for (const seed of SEEDS) {
      const t = watchtower(seed);
      const s = new Solid(t);
      const { w, d } = t.size;
      const inside: [number, number][] = [];
      for (let z = 0; z < d; z++) for (let x = 0; x < w; x++) if (!s.solid(x, 0, z) && s.enclosed(x, z)) inside.push([x, z]);
      expect(inside.length, `seed ${seed}`).toBeGreaterThan(0);
      // Water on the interior floor spreads through air at y 0: from every interior cell it leaves the footprint.
      for (const [x, z] of inside) {
        const seen = new Set([`${x},${z}`]);
        const q: [number, number][] = [[x, z]];
        let drains = false;
        while (q.length > 0 && !drains) {
          const [cx, cz] = q.pop()!;
          for (const [dx, dz] of N4) {
            const nx = cx + dx;
            const nz = cz + dz;
            if (!s.inFootprint(nx, nz)) drains = true;
            else if (!s.solid(nx, 0, nz) && !seen.has(`${nx},${nz}`)) {
              seen.add(`${nx},${nz}`);
              q.push([nx, nz]);
            }
          }
        }
        expect(drains, `seed ${seed} interior ${x},${z}`).toBe(true);
      }
    }
  });

  it("leaves at least four clear blocks under the arch's span", () => {
    for (const seed of SEEDS) {
      const t = ruinedArch(seed);
      const s = new Solid(t);
      const span: [number, number][] = [];
      for (let z = 0; z < t.size.d; z++) for (let x = 0; x < t.size.w; x++) if (s.masonry(x, z) && !s.solid(x, 0, z)) span.push([x, z]);
      expect(span.length, `seed ${seed}`).toBeGreaterThan(0);
      for (const [x, z] of span) {
        const lowest = Math.min(...t.cells.filter(c => c.x === x && c.z === z).map(c => c.y));
        expect(lowest, `seed ${seed} span column ${x},${z}`).toBeGreaterThanOrEqual(4);
      }
      // The span joins the two pillars: along one row, masonry runs unbroken over the opening from pillar to pillar.
      const rows = [...new Set(span.map(([, z]) => z))];
      expect(
        rows.some(z => {
          const xs = span.filter(([, sz]) => sz === z).map(([x]) => x);
          const [a, b] = [Math.min(...xs), Math.max(...xs)];
          for (let x = a; x <= b; x++) if (!s.masonry(x, z)) return false;
          return s.solid(a - 1, 0, z) && s.solid(b + 1, 0, z);
        }),
        `seed ${seed}`,
      ).toBe(true);
    }
  });

  it("steps the altar: a cut-stone base with a narrower slab centred on it, and at most one base corner gone", () => {
    const chipped = new Set<string>();
    for (const seed of SEEDS) {
      const t = stoneAltar(seed);
      const s = new Solid(t);
      const { w, d } = t.size;
      for (const c of t.cells) expect(c.material, `seed ${seed}`).toBe("cut_stone");
      const gone: string[] = [];
      for (let z = 0; z < d; z++)
        for (let x = 0; x < w; x++) {
          const end = x === 0 || x === w - 1;
          expect(s.solid(x, 1, z), `seed ${seed} slab ${x},${z}`).toBe(!end);
          if (!s.solid(x, 0, z)) {
            expect(end, `seed ${seed} base ${x},${z}`).toBe(true);
            gone.push(`${x},${z}`);
          }
        }
      expect(gone.length, `seed ${seed}`).toBeLessThanOrEqual(1);
      chipped.add(gone[0] ?? "whole");
    }
    // Over the seeds, every corner breaks away at some altar, and some altars are whole.
    expect(chipped.size).toBe(5);
  });

  it("makes boulders at least two blocks tall", () => {
    for (const seed of SEEDS) {
      const t = boulder(seed);
      const s = new Solid(t);
      expect(Math.max(...[0, 1].flatMap(x => [0, 1].map(z => s.top(x, z)))), `seed ${seed}`).toBeGreaterThanOrEqual(2);
    }
  });

  it("steps broken ruin tops by at most one block between neighbouring masonry columns", () => {
    for (const [name, b] of Object.entries(RUINS))
      for (const seed of SEEDS) {
        const t = b.build(seed);
        const s = new Solid(t);
        for (let z = 0; z < t.size.d; z++)
          for (let x = 0; x < t.size.w; x++) {
            if (!s.masonry(x, z)) continue;
            for (const [dx, dz] of [[1, 0], [0, 1]] as const) {
              if (!s.inFootprint(x + dx, z + dz) || !s.masonry(x + dx, z + dz)) continue;
              expect(Math.abs(s.top(x, z) - s.top(x + dx, z + dz)), `${name} seed ${seed} columns ${x},${z} and ${x + dx},${z + dz}`).toBeLessThanOrEqual(1);
            }
          }
      }
  });

  describe("watchtower trip", () => {
    /** The ladder lines that reach the tower's highest surface: [ladder column, mount column]. */
    function ladderLines(t: BlockTemplate): [number, number, number, number][] {
      const s = new Solid(t);
      const top = Math.max(...t.cells.map(c => c.y + 1));
      const lines: [number, number, number, number][] = [];
      for (let mz = 0; mz < t.size.d; mz++)
        for (let mx = 0; mx < t.size.w; mx++) {
          if (s.top(mx, mz) !== top) continue;
          for (const [dx, dz] of N4) {
            const [lx, lz] = [mx + dx, mz + dz];
            // The ladder column lies inside the footprint, so its clearance is the template's to give, and on an outer face.
            if (!s.inFootprint(lx, lz) || s.enclosed(lx, lz)) continue;
            // Each rung is mounted on a solid block (internal/world/ladder.go): the mount column is solid from the ground to the top.
            let ok = true;
            for (let y = 0; y < top; y++) if (!s.solid(mx, y, mz)) ok = false;
            // Every line cell has four clear body cells, and the top rung has its fifth clear to step up (blocknav.go clearAbove).
            for (let y = 0; y <= top + 3; y++) if (s.solid(lx, y, lz)) ok = false;
            // The wall top beside the last rung is a standing position.
            if (ok && s.standable(mx, top, mz)) lines.push([lx, lz, mx, mz]);
          }
        }
      return lines;
    }

    it("has an outer face with a ladder line from the ground to its top, and a standable top", () => {
      for (const seed of SEEDS) {
        const t = watchtower(seed);
        // The top is the tower's full height, the old asset's 7 m.
        expect(Math.max(...t.cells.map(c => c.y + 1)), `seed ${seed}`).toBe(14);
        expect(ladderLines(t).length, `seed ${seed}`).toBeGreaterThan(0);
      }
    });

    it("cannot be walked to its top without ladders", () => {
      for (const seed of SEEDS) {
        const t = watchtower(seed);
        const s = new Solid(t);
        const top = Math.max(...t.cells.map(c => c.y + 1));
        const key = (x: number, y: number, z: number) => `${x},${y},${z}`;
        const queue: [number, number, number][] = [];
        const seen = new Set<string>();
        for (let z = 0; z < t.size.d; z++)
          for (let x = 0; x < t.size.w; x++)
            if (s.standable(x, 0, z)) {
              queue.push([x, 0, z]);
              seen.add(key(x, 0, z));
            }
        let highest = 0;
        while (queue.length > 0) {
          const [x, y, z] = queue.pop()!;
          highest = Math.max(highest, y);
          for (const [dx, dz] of N4)
            for (const dy of [-1, 0, 1]) {
              const [nx, ny, nz] = [x + dx, y + dy, z + dz];
              if (!s.inFootprint(nx, nz) || seen.has(key(nx, ny, nz)) || !s.standable(nx, ny, nz)) continue;
              // A step up needs the lower cell's fifth body cell clear; a step down, the same of the cell below.
              if (dy === 1 && s.solid(x, y + 4, z)) continue;
              if (dy === -1 && s.solid(nx, ny + 4, nz)) continue;
              seen.add(key(nx, ny, nz));
              queue.push([nx, ny, nz]);
            }
        }
        expect(highest, `seed ${seed}`).toBeLessThan(top);
      }
    });
  });
});

describe("stamps", () => {
  const T: BlockTemplate = {
    id: "test.l",
    size: { w: 3, h: 2, d: 2 },
    // An L of blocks and a rung mounted on the first: at rotation 0 a ladder's mount is the cell at z − 1.
    cells: [
      { x: 0, y: 0, z: 0, material: "cut_stone" },
      { x: 1, y: 0, z: 0, material: "stone_wall" },
      { x: 2, y: 0, z: 0, material: "cobble" },
      { x: 2, y: 1, z: 1, material: "stone_wall" },
    ],
    objects: [{ itemType: "furniture.ladder", x: 0, y: 0, z: 1, rotation: 0 }],
  };
  const anchor = { x: 100, y: 20, z: -40 };
  /** The block behind a ladder at each quarter turn, as internal/world/ladder.go's ladderBacks. */
  const BACK: [number, number][] = [
    [0, -1],
    [-1, 0],
    [0, 1],
    [1, 0],
  ];
  const ROTATIONS: Rotation[] = [0, 1, 2, 3];

  it("stamps into the rotated footprint at its anchor, on the anchor's layer", () => {
    const full: BlockTemplate = { ...T, cells: [], objects: [] };
    for (let z = 0; z < 2; z++) for (let x = 0; x < 3; x++) full.cells.push({ x, y: 0, z, material: "stone" });
    for (const rotation of ROTATIONS) {
      const [w, d] = rotation % 2 === 0 ? [3, 2] : [2, 3];
      const got = stampCells({ template: full, anchor, rotation })
        .map(c => `${c.x},${c.y},${c.z}`)
        .sort();
      const want: string[] = [];
      for (let z = 0; z < d; z++) for (let x = 0; x < w; x++) want.push(`${anchor.x + x},${anchor.y},${anchor.z + z}`);
      expect(got, `rotation ${rotation}`).toEqual(want.sort());
    }
  });

  it("turns cells as the kernel's quarter turns: yaw r·π/2, so a quarter turn takes +z to +x", () => {
    const at = (rotation: Rotation) => stampCells({ template: T, anchor, rotation }).map(({ x, y, z, material }): TemplateCell => ({ x: x - anchor.x, y: y - anchor.y, z: z - anchor.z, material }));
    expect(at(0)).toEqual(T.cells);
    // (x, z) → (z, w − 1 − x), then (w − 1 − x, d − 1 − z), then (d − 1 − z, x).
    expect(at(1)).toEqual([
      { x: 0, y: 0, z: 2, material: "cut_stone" },
      { x: 0, y: 0, z: 1, material: "stone_wall" },
      { x: 0, y: 0, z: 0, material: "cobble" },
      { x: 1, y: 1, z: 0, material: "stone_wall" },
    ]);
    expect(at(2)).toEqual([
      { x: 2, y: 0, z: 1, material: "cut_stone" },
      { x: 1, y: 0, z: 1, material: "stone_wall" },
      { x: 0, y: 0, z: 1, material: "cobble" },
      { x: 0, y: 1, z: 0, material: "stone_wall" },
    ]);
    expect(at(3)).toEqual([
      { x: 1, y: 0, z: 0, material: "cut_stone" },
      { x: 1, y: 0, z: 1, material: "stone_wall" },
      { x: 1, y: 0, z: 2, material: "cobble" },
      { x: 0, y: 1, z: 2, material: "stone_wall" },
    ]);
  });

  it("turns objects with their stamp, so a ladder stays mounted on its block", () => {
    for (const base of ROTATIONS)
      for (const rotation of ROTATIONS) {
        // A rung in the middle of a 3 × 3 footprint, its mount behind it for the rung's own rotation.
        const [bx, bz] = BACK[base]!;
        const template: BlockTemplate = {
          id: "test.rung",
          size: { w: 3, h: 1, d: 3 },
          cells: [{ x: 1 + bx, y: 0, z: 1 + bz, material: "cut_stone" }],
          objects: [{ itemType: "furniture.ladder", x: 1, y: 0, z: 1, rotation: base }],
        };
        const stamp = { template, anchor, rotation };
        const [o] = stampObjects(stamp);
        const [mount] = stampCells(stamp);
        expect(o!.rotation, `ladder ${base} stamp ${rotation}`).toBe((base + rotation) % 4);
        expect(o!.itemType).toBe("furniture.ladder");
        expect(o!.y).toBe(anchor.y);
        const [dx, dz] = BACK[o!.rotation]!;
        expect({ x: o!.x + dx, z: o!.z + dz }, `ladder ${base} stamp ${rotation}`).toEqual({ x: mount!.x, z: mount!.z });
      }
  });
});
