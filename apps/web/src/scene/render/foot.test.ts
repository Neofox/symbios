import { describe, expect, it } from "vitest";
import { fixture, floor } from "../blocks/test-fixture.ts";
import { footY } from "./entities.ts";

// Default fixture: origin (-4, -2, -4) m, 0.5 m blocks; the stone floor (layers 0..3) tops out at y = 0.
// A one-block step: column x in [1, 1.5) tops out at 0.5. A plank deck over x in [4, 6) at y = 2..2.5.
const { ground } = fixture((set) => {
  floor(set);
  for (let z = 0; z < 32; z++) set(10, 4, z, "stone");
  for (let x = 16; x < 20; x++) for (let z = 0; z < 32; z++) set(x, 8, z, "plank");
}, []);

describe("footY: cosmetic feet on block support near the authoritative pose", () => {
  it("meets a one-block step halfway up an interpolated pose, on either side of the boundary", () => {
    expect(footY(ground, 1.25, 0.25, 2)).toBe(0.5); // already in the higher column
    expect(footY(ground, 0.75, 0.25, 2)).toBe(0); // still in the lower one
    expect(footY(ground, 1.25, 0.5, 2)).toBe(0.5);
  });

  it("keeps a creature under a deck on the ground below it", () => {
    expect(footY(ground, 5, 0, 2)).toBe(0);
    expect(footY(ground, 5, 0.1, 2)).toBe(0);
  });

  it("stands a creature on the deck on the deck", () => {
    expect(footY(ground, 5, 2.5, 2)).toBe(2.5);
    expect(footY(ground, 5, 2.45, 2)).toBe(2.5);
  });

  it("keeps the pose's own Y without nearby support", () => {
    expect(footY(ground, 3, 5, 2)).toBe(5); // floor 5 m below
    expect(footY(ground, 40, 0.2, 2)).toBe(0.2); // outside the volume
    expect(footY(undefined, 3, 0.2, 2)).toBe(0.2); // no verified ground yet
  });
});
