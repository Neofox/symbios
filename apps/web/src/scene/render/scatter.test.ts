import { BoxGeometry, InstancedMesh, Matrix4, MeshBasicMaterial, OrthographicCamera, Vector3 } from "three";
import { describe, expect, it, vi } from "vitest";
import { body, fixture, floor, type Setter } from "../blocks/test-fixture.ts";
import { AssetLibrary } from "./assets.ts";
import { addConstructionColumns, buildScatter, type Scatter } from "./scatter.ts";

// Default fixture: origin (-4, -2, -4) m, 0.5 m blocks, 32 blocks a side. A meadow (layer 4) tops
// out at y = 0.5 everywhere, except:
// - a plank deck at layer 8 covers bx 0..7 (x -4..0 m): the deck is the exterior top there;
// - a pool (layer 5) covers bx, bz 24..31 (x, z 8..12 m): its bed is under water.
const meadow = (top = (_x: number, _z: number) => "meadow_grass") => (set: Setter) => {
  floor(set);
  for (let x = 0; x < 32; x++) for (let z = 0; z < 32; z++) set(x, 4, z, top(x, z));
  for (let x = 0; x < 8; x++) for (let z = 0; z < 32; z++) set(x, 8, z, "plank");
  for (let x = 24; x < 32; x++) for (let z = 24; z < 32; z++) set(x, 5, z, "water");
};
const pool = [body("wat_pool", { x: 24, y: 5, z: 24 }, 1000)];
const world = fixture(meadow(), pool);

function library(): AssetLibrary {
  const lib = new AssetLibrary("/");
  const piece = { name: "p", geometry: new BoxGeometry(0.1, 0.1, 0.1), material: new MeshBasicMaterial(), matrix: new Matrix4() };
  vi.spyOn(lib, "definition").mockReturnValue({} as never);
  vi.spyOn(lib, "get").mockResolvedValue({ placeholder: false, levels: new Map([[1, [piece]]]) } as never);
  return lib;
}

const camera = new OrthographicCamera(-8, 8, 8, -8, 0.1, 100);
camera.position.set(4, 50, 4);
camera.lookAt(4, 0, 4);

/** Every drawn instance position, sorted. */
function instances(s: Scatter): [number, number, number][] {
  s.update(camera, 900);
  const out: [number, number, number][] = [];
  const m = new Matrix4();
  const p = new Vector3();
  for (const o of s.group.children) {
    if (!(o instanceof InstancedMesh)) continue;
    for (let i = 0; i < o.count; i++) {
      o.getMatrixAt(i, m);
      p.setFromMatrixPosition(m);
      out.push([p.x, p.y, p.z]);
    }
  }
  return out.sort((a, b) => a[0] - b[0] || a[2] - b[2] || a[1] - b[1]);
}

describe("scatter on the verified block world", () => {
  it("grows only on exposed, dry exterior tops of its materials, at their height", async () => {
    const s = await buildScatter(world.ground, library());
    const all = instances(s);
    expect(all.length).toBeGreaterThan(20);
    for (const [x, y, z] of all) {
      expect(x >= 0, `under the deck at ${x},${z}`).toBe(true);
      expect(x < 8 || z < 8, `under water at ${x},${z}`).toBe(true);
      expect(y).toBe(0.5);
    }
    s.dispose();
  });

  it("is a pure function of the block world", async () => {
    const a = instances(await buildScatter(world.ground, library()));
    const b = instances(await buildScatter(fixture(meadow(), pool).ground, library()));
    expect(b).toEqual(a);
  });

  it("hides the columns a construction stands on", async () => {
    const s = await buildScatter(world.ground, library());
    const v = world.store.volume;
    const inside = ([x, , z]: number[]) => x! >= 4 && x! < 8 && z! >= -4 && z! < 0;
    expect(instances(s).some(inside)).toBe(true);
    const cells = new Set<number>();
    addConstructionColumns(cells, { anchor: { x: 16, y: 0, z: 0 }, rotation: 0, footprint: { width: 8, depth: 8 } } as never, v);
    s.hideCells(cells);
    const after = instances(s);
    expect(after.some(inside)).toBe(false);
    expect(after.length).toBeGreaterThan(0);
  });

  it("follows a verified edit over the chunks it changed", async () => {
    const s = await buildScatter(world.ground, library());
    // x, z in [0, 8) m: blocks 8..23.
    const area = ([x, , z]: number[]) => x! >= 0 && x! < 8 && z! >= 0 && z! < 8;
    expect(instances(s).some(area)).toBe(true);
    const edited = fixture(meadow((x, z) => (x >= 8 && x < 24 && z >= 8 && z < 24 ? "plank" : "meadow_grass")), pool);
    const changed = [0, 1, 2, 3];
    s.setGround(edited.ground, changed);
    const after = instances(s);
    expect(after.some(area)).toBe(false);
    expect(after.length).toBeGreaterThan(0);
  });
});
