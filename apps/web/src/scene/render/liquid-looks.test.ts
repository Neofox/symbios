import { describe, expect, it } from "vitest";
import { FALL_DEFAULTS, fallLook, LIQUID_LOOKS, liquidLook } from "./liquid-looks.ts";

describe("liquid looks (plan 5, L3, I33)", () => {
  it("water's look is today's colour and opacity, with the default falls", () => {
    expect(liquidLook("water")).toEqual({ color: [28, 191, 255], opacity: 192 / 255, fall: FALL_DEFAULTS });
    expect(LIQUID_LOOKS.water).toBe(liquidLook("water"));
    expect(liquidLook("water").fall).toBe(FALL_DEFAULTS);
    expect(Object.keys(LIQUID_LOOKS)).toEqual(["water"]);
  });

  it("water's falls are the look gate's defaults (V3)", () => {
    const f = FALL_DEFAULTS;
    expect(f.cube).toBe(0.5 / 8); // 1/8 block
    // Water's colour mixed 40 % toward white.
    const water = liquidLook("water").color;
    f.color.forEach((c, k) => expect(c).toBeCloseTo(water[k]! + 0.4 * (255 - water[k]!), 9));
    expect(f.headMm).toEqual([125, 2000]);
    expect([f.referenceHeadMm, f.perLip, f.speed, f.gravity]).toEqual([375, 16, 0.5, 9.8]);
    expect(f.perLipRange).toEqual([4, 32]);
    expect(f.speedRange).toEqual([0.2, 1.0]);
    expect(Object.isFrozen(f) && Object.isFrozen(f.color) && Object.isFrozen(f.headMm)).toBe(true);
  });

  it("the dense falls preset doubles the cube and the cubes per lip, within the range's cap (look gate)", () => {
    expect(fallLook("water")).toBe(FALL_DEFAULTS);
    expect(fallLook("water", "default")).toBe(FALL_DEFAULTS);
    const dense = fallLook("water", "dense");
    expect(dense).toEqual({ ...FALL_DEFAULTS, cube: 0.125, perLip: 32, perLipRange: [8, 32] });
    // The same object on every call, so an emitter's look compares equal between publications.
    expect(fallLook("water", "dense")).toBe(dense);
    expect(Object.isFrozen(dense) && Object.isFrozen(dense.perLipRange)).toBe(true);
    // The shipped defaults are untouched.
    expect([FALL_DEFAULTS.cube, FALL_DEFAULTS.perLip, FALL_DEFAULTS.perLipRange]).toEqual([0.0625, 16, [4, 32]]);
    expect(() => fallLook("test_slurry", "dense")).toThrow(/"test_slurry"/);
  });

  it("`liquidLook` throws for an unknown slug", () => {
    expect(() => liquidLook("test_slurry")).toThrow(/"test_slurry"/);
    // Not a key of the table, though every object has it.
    expect(() => liquidLook("constructor")).toThrow(/"constructor"/);
  });
});
