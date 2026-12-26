import { expect, it } from "vitest";
import { body, fixture } from "../blocks/test-fixture.ts";
import { islandBlocks } from "../fixtures/island-export.ts";
import { BOOKMARKS } from "../render/camera.ts";
import { waterside } from "./waterside.ts";

it("hears open water above the bed and falls silent as it freezes or is built over", () => {
  const pond = (ice: boolean, covered: boolean) => fixture(set => {
    for (let z = 0; z < 16; z++) for (let x = 0; x < 16; x++) {
      set(x, 1, z, "stone");
      set(x, 2, z, "water");
      set(x, 3, z, "water");
      if (covered) set(x, 4, z, "plank");
    }
  }, [{ ...body("wb_pond", { x: 0, y: 2, z: 0 }, 0), ...(ice ? { frozen: true } : {}) }]).ground;
  const open = pond(false, false);
  const near = waterside(open, 0, 0, 4);
  expect(near.water).toBeGreaterThan(0.95);
  expect(near.shore).toBe(0);
  expect(waterside(open, 0, 0, 70).water).toBeLessThan(near.water);
  expect(waterside(open, 6, 0, 4).water).toBeLessThan(near.water);
  expect(waterside(open, 0, 0, 400)).toEqual({ shore: 0, water: 0 });
  for (const ground of [undefined, pond(true, false), pond(false, true)]) {
    expect(waterside(ground, 0, 0, 4)).toEqual({ shore: 0, water: 0 });
  }
});

it("puts surf at the cove, a quieter wash over the island and inland water at the pond and spring", () => {
  const { ground } = islandBlocks();
  const hear = (name: string, distance: number) => {
    const [x, , z] = BOOKMARKS[name]!.target;
    return waterside(ground, x, z, distance);
  };
  const cove = hear("cove", 60), above = hear("island", 410);
  expect(cove.shore).toBeGreaterThan(0.6);
  expect(cove.water).toBe(0);
  expect(above.shore).toBeGreaterThan(0);
  expect(above.shore).toBeLessThan(cove.shore / 2);
  expect(above.water).toBe(0);
  for (const name of ["pond", "spring", "falls", "bank"]) {
    const sound = hear(name, 24);
    expect(sound.water).toBeGreaterThan(0.4);
    expect(sound.shore).toBeLessThan(0.05);
  }
  expect(hear("cottage", 22)).toEqual({ shore: 0, water: 0 });
});
