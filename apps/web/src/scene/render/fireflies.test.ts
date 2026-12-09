import { describe, expect, it } from "vitest";
import { body, fixture, floor } from "../blocks/test-fixture.ts";
import { createFireflies } from "./fireflies.ts";

// Default fixture (origin (-4, -2, -4) m, 0.5 m blocks): a meadow tops out at 0.5 m on x < 4 m,
// stone elsewhere; a pool (pond bed at layer 4, water at layers 5..6, level 1.5 m) at x, z 8..12 m.
const { ground } = fixture((set) => {
  floor(set);
  for (let x = 0; x < 32; x++)
    for (let z = 0; z < 32; z++) {
      const pond = x >= 24 && z >= 24;
      set(x, 4, z, pond ? "pond_bed" : x < 16 ? "meadow_grass" : "stone");
      if (pond) for (const y of [5, 6]) set(x, y, z, "water");
    }
}, [body("wat_pool", { x: 24, y: 5, z: 24 }, 1500)]);

describe("fireflies on the verified block world", () => {
  it("hover over the meadow and above the pond's surface, never over bare stone", () => {
    const f = createFireflies(ground, 40);
    const a = f.points.geometry.getAttribute("position");
    expect(a.count).toBe(40);
    let overPond = 0;
    for (let i = 0; i < a.count; i++) {
      const [x, y, z] = [a.getX(i), a.getY(i), a.getZ(i)];
      const pond = x >= 8 && z >= 8;
      expect(pond || x < 4, `over stone at ${x},${z}`).toBe(true);
      expect(y).toBeGreaterThanOrEqual((pond ? 1.5 : 0.5) + 0.35);
      expect(y).toBeLessThanOrEqual((pond ? 1.5 : 0.5) + 1.25);
      if (pond) overPond++;
    }
    expect(overPond).toBeGreaterThan(0);
    f.dispose();
  });
});
