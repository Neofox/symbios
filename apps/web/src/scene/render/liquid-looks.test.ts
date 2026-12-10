import { describe, expect, it } from "vitest";
import { LIQUID_LOOKS, liquidLook } from "./liquid-looks.ts";

describe("liquid looks (plan 5, L3, I33)", () => {
  it("water's look is today's colour and opacity", () => {
    expect(liquidLook("water")).toEqual({ color: [28, 191, 255], opacity: 192 / 255 });
    expect(LIQUID_LOOKS.water).toBe(liquidLook("water"));
    expect(Object.keys(LIQUID_LOOKS)).toEqual(["water"]);
  });

  it("`liquidLook` throws for an unknown slug", () => {
    expect(() => liquidLook("test_slurry")).toThrow(/"test_slurry"/);
    // Not a key of the table, though every object has it.
    expect(() => liquidLook("constructor")).toThrow(/"constructor"/);
  });
});
